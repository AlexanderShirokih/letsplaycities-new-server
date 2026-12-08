package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lps/internal/game"
	"lps/internal/geo"
	"lps/internal/pack"
)

// writeRealPack builds the v82 pack from the repository sources into dir.
func writeRealPack(t *testing.T, dir string) []byte {
	t.Helper()

	root := filepath.Join("..", "..")

	raw, err := os.ReadFile(filepath.Join(root, "testdata", "dict", "data-82.db2"))
	if err != nil {
		t.Fatal(err)
	}

	data, err := pack.LoadData(filepath.Join(root, "dictdata"))
	if err != nil {
		t.Fatal(err)
	}

	table, err := geo.LoadTable(filepath.Join(root, "geodata", "cities-geo.tsv"))
	if err != nil {
		t.Fatal(err)
	}

	allow := pack.Allow{
		Renamed: []string{"нур-султан"},
		Listed:  strings.Split("аризона,делавэр,калифорния,монтана,пенсильвания,флорида,белиз", ","),
	}

	var buf bytes.Buffer
	if err := pack.Build(&buf, raw, table, data, allow); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "data-82.lpspack"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	return raw
}

func get(t *testing.T, url string) (int, []byte) {
	t.Helper()

	resp, err := http.Get(url) //nolint:noctx // test against a loopback server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return resp.StatusCode, b
}

func TestServesPackFromDataDir(t *testing.T) {
	cfg := testConfig(t, false)
	db2 := writeRealPack(t, cfg.DataDir)
	base := "http://" + startServer(t, cfg)

	code, body := get(t, base+"/v1/pack")
	if code != 200 || !strings.Contains(string(body), `"version":82`) || !strings.Contains(string(body), `"format":1`) {
		t.Fatalf("/v1/pack: %d %s", code, body)
	}

	code, body = get(t, base+"/v1/pack/82.lpspack")
	if code != 200 {
		t.Fatalf("pack file: %d", code)
	}

	if _, err := pack.Parse(body); err != nil {
		t.Fatalf("served pack does not parse: %v", err)
	}

	code, body = get(t, base+"/v1/dictionary/82.db2")
	if code != 200 || !bytes.Equal(body, db2) {
		t.Fatalf("legacy dictionary: %d, %d bytes", code, len(body))
	}
}

func TestLegacyDictionaryStillServed(t *testing.T) {
	base := "http://" + startServer(t, testConfig(t, true))

	if code, _ := get(t, base+"/v1/dictionary/80.db2"); code != 200 {
		t.Fatalf("legacy file: %d", code)
	}

	if code, _ := get(t, base+"/v1/pack"); code != 404 {
		t.Fatalf("no pack must be 404, got %d", code)
	}
}

func TestCorruptPackStopsStartup(t *testing.T) {
	cfg := testConfig(t, true) // a valid data-80.db2 is there too
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "data-99.lpspack"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = ln.Close() }()

	err = run(context.Background(), cfg, ln, game.RealClock{})
	if err == nil || !strings.Contains(err.Error(), "data-99.lpspack") {
		t.Fatalf("want a pack error, got %v", err)
	}
}

func TestBrokenGeoStartsClassicOnly(t *testing.T) {
	cfg := testConfig(t, false)
	db2 := writeRealPack(t, cfg.DataDir)
	path := filepath.Join(cfg.DataDir, "data-82.lpspack")

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// geo.bin of another version with a good checksum: only the coordinates are wrong
	var geoBin bytes.Buffer
	if err := geo.Write(&geoBin, 81, nil); err != nil {
		t.Fatal(err)
	}

	broken := repack(t, raw, "geo.bin", geoBin.Bytes())
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}

	base := startServer(t, cfg)

	if code, _ := get(t, "http://"+base+"/v1/pack"); code != 404 {
		t.Fatalf("a broken pack must not be served: %d", code)
	}

	code, body := get(t, "http://"+base+"/v1/dictionary/82.db2")
	if code != 200 || !bytes.Equal(body, db2) {
		t.Fatalf("dictionary: %d, %d bytes", code, len(body))
	}

	if code, body := get(t, "http://"+base+"/v1/dictionary"); code != 200 || !strings.Contains(string(body), `"version":82`) {
		t.Fatalf("dictionary meta: %d %s", code, body)
	}

	a := login(t, base, "device-a", "Alice")
	a.dial()

	if m := hello(a, `,"features":["route"]`); m["features"] != nil {
		t.Fatalf("welcome offers route without geo: %v", m)
	}
}

// repack replaces one file of a pack and fixes its checksum in the manifest.
func repack(t *testing.T, raw []byte, name string, content []byte) []byte {
	t.Helper()

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}

	files := map[string][]byte{}

	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = b
	}

	var m pack.Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(content)
	m.Files[name] = hex.EncodeToString(sum[:])
	files[name] = content
	files["manifest.json"], _ = json.Marshal(m)

	var out bytes.Buffer

	zw := zip.NewWriter(&out)

	for n, b := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write(b)
	}

	_ = zw.Close()

	return out.Bytes()
}

func hello(c *client, features string) map[string]any {
	c.send(`{"type":"hello","protocol":1,"client":"e2e"` + features + `}`)

	return c.expect("welcome")
}

func TestRouteOffWithoutPack(t *testing.T) {
	base := startServer(t, testConfig(t, true))
	a := login(t, base, "device-a", "Alice")
	a.dial()

	if m := hello(a, `,"features":["route"]`); m["features"] != nil {
		t.Fatalf("welcome offers route without geo: %v", m)
	}

	a.send(`{"type":"find","variant":"route"}`)
	a.expect("error")
}

func TestRouteGameEndToEnd(t *testing.T) {
	cfg := testConfig(t, false)
	writeRealPack(t, cfg.DataDir)
	base := startServer(t, cfg)
	a, b := login(t, base, "device-a", "Alice"), login(t, base, "device-b", "Bob")

	for _, c := range []*client{a, b} {
		c.dial()

		if m := hello(c, `,"features":["route"]`); m["features"] == nil {
			t.Fatalf("welcome has no features: %v", m)
		}

		c.send(`{"type":"find","variant":"route"}`)
		c.expect("queued")
	}

	if m := a.expect("match"); m["variant"] != "route" || m["movesPerPlayer"] != float64(15) || m["youStart"] != true {
		t.Fatalf("match: %v", m)
	}

	b.expect("match")

	a.send(`{"type":"word","text":"москва"}`)

	if m := b.expect("word"); m["km"] != float64(0) {
		t.Fatalf("first word: %v", m)
	}

	a.expect("word")
	b.send(`{"type":"word","text":"анапа"}`)

	m := a.expect("word")
	if km, _ := m["km"].(float64); km < 1000 || km > 1500 {
		t.Fatalf("москва - анапа: %v", m)
	}

	b.send(`{"type":"leave"}`)

	over := a.expect("gameOver")
	score, _ := over["km"].(map[string]any)

	if over["reason"] != "surrender" || over["loser"] != float64(b.id) || score[itoa(b.id)] != m["km"] {
		t.Fatalf("gameOver: %v", over)
	}

	hist, _ := a.request("GET", "/v1/history", nil)["games"].([]any)
	if len(hist) != 1 || hist[0].(map[string]any)["variant"] != "route" {
		t.Fatalf("history: %v", hist)
	}
}
