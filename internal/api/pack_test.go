package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"lps/internal/dict"
	"lps/internal/pack"
)

func testPack(t *testing.T) (*pack.Pack, []byte) {
	t.Helper()

	db2, err := os.ReadFile(testDictPath)
	if err != nil {
		t.Fatal(err)
	}

	d, err := dict.Parse(bytes.NewReader(db2))
	if err != nil {
		t.Fatal(err)
	}

	raw := []byte("pretend this is a zip")
	sum := sha256.Sum256(raw)

	return &pack.Pack{
		Manifest:  pack.Manifest{Format: 1, Version: 80},
		Dict:      d,
		CitiesDB2: db2,
		Raw:       raw,
		SHA256:    hex.EncodeToString(sum[:]),
	}, db2
}

func TestPackEndpoints(t *testing.T) {
	p, _ := testPack(t)
	e := newTestServerWith(t, 1000, func(deps *Deps) {
		deps.Dict = func() *dict.Dictionary { return p.Dict }
		deps.Pack = func() *pack.Pack { return p }
	})

	resp, data := e.do("GET", "/v1/pack", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("meta: %d %s", resp.StatusCode, data)
	}

	var meta struct {
		Version int    `json:"version"`
		Format  int    `json:"format"`
		Size    int64  `json:"size"`
		SHA256  string `json:"sha256"`
	}

	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}

	if meta.Version != 80 || meta.Format != 1 || meta.Size != int64(len(p.Raw)) || meta.SHA256 != p.SHA256 {
		t.Fatalf("meta: %+v", meta)
	}

	resp, data = e.do("GET", "/v1/pack/80.lpspack", "", nil)
	if resp.StatusCode != 200 || !bytes.Equal(data, p.Raw) {
		t.Fatalf("file: %d %q", resp.StatusCode, data)
	}

	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control %q", cc)
	}

	for _, path := range []string{"/v1/pack/79.lpspack", "/v1/pack/80", "/v1/pack/80.db2", "/v1/pack/x.lpspack"} {
		resp, data = e.do("GET", path, "", nil)
		e.wantError(resp, data, 404, "not_found")
	}
}

func TestPackEndpointsWithoutPack(t *testing.T) {
	e := newTestServerWith(t, 1000, nil)

	for _, path := range []string{"/v1/pack", "/v1/pack/80.lpspack"} {
		resp, data := e.do("GET", path, "", nil)
		e.wantError(resp, data, 404, "not_found")
	}
}

// Old clients keep reading /v1/dictionary; with a pack it serves cities.db2 from the pack.
func TestDictionaryFromPack(t *testing.T) {
	p, db2 := testPack(t)
	e := newTestServerWith(t, 1000, func(deps *Deps) {
		deps.Dict = func() *dict.Dictionary { return p.Dict }
		deps.Pack = func() *pack.Pack { return p }
	})

	resp, data := e.do("GET", "/v1/dictionary", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("meta: %d %s", resp.StatusCode, data)
	}

	var meta struct {
		Version int    `json:"version"`
		Size    int64  `json:"size"`
		SHA256  string `json:"sha256"`
	}

	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(db2)
	if meta.Version != 80 || meta.Size != int64(len(db2)) || meta.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("meta: %+v", meta)
	}

	resp, data = e.do("GET", "/v1/dictionary/80.db2", "", nil)
	if resp.StatusCode != 200 || !bytes.Equal(data, db2) {
		t.Fatalf("file: %d, %d bytes", resp.StatusCode, len(data))
	}

	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control %q", cc)
	}

	resp, data = e.do("GET", "/v1/dictionary/79.db2", "", nil)
	e.wantError(resp, data, 404, "not_found")
}
