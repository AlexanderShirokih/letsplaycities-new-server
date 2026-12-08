package main

import (
	"bytes"
	"context"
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
