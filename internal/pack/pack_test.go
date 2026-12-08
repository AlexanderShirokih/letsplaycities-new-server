package pack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"lps/internal/dict"
	"lps/internal/geo"
)

func dictBytes(t *testing.T, version int, names ...string) []byte {
	t.Helper()

	var cities []dict.City
	for _, n := range names {
		cities = append(cities, dict.City{Name: n, Diff: 1, Country: 7})
	}

	var buf bytes.Buffer
	if err := dict.Write(&buf, uint32(version), cities); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func buildGood(t *testing.T) []byte {
	t.Helper()

	var out bytes.Buffer

	raw := dictBytes(t, 5, "москва", "ростов-на-дону", "алматы", "армения")
	if err := Build(&out, raw, goodTable(), goodData(), Allow{}); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

func TestBuildAndParse(t *testing.T) {
	raw := buildGood(t)

	p, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	if p.Manifest.Format != 1 || p.Manifest.Version != 5 || p.Dict.Version != 5 {
		t.Fatalf("manifest %+v", p.Manifest)
	}

	if !p.Dict.Contains("москва") || len(p.Geo) != 4 {
		t.Fatalf("dict/geo: %d points", len(p.Geo))
	}

	sum := sha256.Sum256(raw)
	if p.SHA256 != hex.EncodeToString(sum[:]) || !bytes.Equal(p.Raw, raw) {
		t.Fatal("raw/sha256")
	}

	if _, err := dict.Parse(bytes.NewReader(p.CitiesDB2)); err != nil {
		t.Fatal(err)
	}

	if len(p.Manifest.Files) != 5 {
		t.Fatalf("files %v", p.Manifest.Files)
	}
}

func TestBuildDeterministic(t *testing.T) {
	if !bytes.Equal(buildGood(t), buildGood(t)) {
		t.Fatal("two builds differ")
	}
}

func TestBuildRejectsInvalid(t *testing.T) {
	d := goodData()
	d.Exclusions.States = []string{"москва"}

	err := Build(io.Discard, dictBytes(t, 5, "москва", "ростов-на-дону", "алматы", "армения"), goodTable(), d, Allow{})
	if err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("got %v", err)
	}
}

// rewrite builds a zip from the good pack with modify applied to the files map.
func rewrite(t *testing.T, raw []byte, modify func(files map[string][]byte)) []byte {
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

	modify(files)

	var out bytes.Buffer

	zw := zip.NewWriter(&out)

	for name, b := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write(b)
	}

	_ = zw.Close()

	return out.Bytes()
}

func TestParseRejects(t *testing.T) {
	good := buildGood(t)

	setManifest := func(f func(m *Manifest)) func(map[string][]byte) {
		return func(files map[string][]byte) {
			var m Manifest
			_ = json.Unmarshal(files["manifest.json"], &m)
			f(&m)
			files["manifest.json"], _ = json.Marshal(m)
		}
	}

	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{"not a zip", []byte("nope"), "zip"},
		{"newer format", rewrite(t, good, setManifest(func(m *Manifest) { m.Format = 2 })), "format 2"},
		{"corrupt file", rewrite(t, good, func(f map[string][]byte) { f["countries.json"] = []byte("[]") }), "sha256"},
		{"missing file", rewrite(t, good, func(f map[string][]byte) { delete(f, "geo.bin") }), "geo.bin"},
		{"version mismatch", rewrite(t, good, setManifest(func(m *Manifest) { m.Version = 6 })), "version"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

// withGeo replaces geo.bin and fixes its checksum in the manifest.
func withGeo(t *testing.T, good, geoBin []byte) []byte {
	t.Helper()

	return rewrite(t, good, func(files map[string][]byte) {
		var m Manifest
		_ = json.Unmarshal(files["manifest.json"], &m)
		files["geo.bin"] = geoBin
		m.Files["geo.bin"] = sum(geoBin)
		files["manifest.json"], _ = json.Marshal(m)
	})
}

func geoBytes(t *testing.T, version uint32, n int) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := geo.Write(&buf, version, make([]geo.Point, n)); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestParseGeoOnlyProblem(t *testing.T) {
	good := buildGood(t)

	tests := map[string][]byte{
		"truncated":  withGeo(t, good, []byte("junk")),
		"wrong size": withGeo(t, good, geoBytes(t, 5, 3)),
		"wrong ver":  withGeo(t, good, geoBytes(t, 6, 4)),
		"bad sha": rewrite(t, good, func(files map[string][]byte) {
			files["geo.bin"] = append([]byte(nil), files["geo.bin"]...)
			files["geo.bin"][len(files["geo.bin"])-1] ^= 0xff
		}),
		"missing": rewrite(t, good, func(files map[string][]byte) { delete(files, "geo.bin") }),
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			p, err := Parse(raw)

			var ge *GeoError
			if p != nil || !errors.As(err, &ge) {
				t.Fatalf("want a GeoError, got %v %v", p, err)
			}

			if ge.Pack == nil || !ge.Pack.Dict.Contains("москва") || len(ge.Pack.CitiesDB2) == 0 || ge.Pack.Geo != nil {
				t.Fatalf("the verified dictionary is not there: %+v", ge.Pack)
			}
		})
	}

	// a manifest that disagrees with cities.db2 is not a geo problem
	bad := rewrite(t, good, func(files map[string][]byte) {
		var m Manifest
		_ = json.Unmarshal(files["manifest.json"], &m)
		m.Version = 6
		files["manifest.json"], _ = json.Marshal(m)
	})

	var ge *GeoError
	if _, err := Parse(bad); err == nil || errors.As(err, &ge) {
		t.Fatalf("want a hard error, got %v", err)
	}
}

func TestLoadLatest(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadLatest(dir); err == nil {
		t.Fatal("empty dir must fail")
	}

	// buildGood produces version 5; name decides which file is "latest".
	good := buildGood(t)
	for _, n := range []string{"data-5.lpspack", "data-x.lpspack", "data-9.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), good, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	p, err := LoadLatest(dir)
	if err != nil || p.Manifest.Version != 5 || filepath.Base(p.Path) != "data-5.lpspack" {
		t.Fatalf("%+v %v", p, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "data-"+strconv.Itoa(7)+".lpspack"), []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadLatest(dir); err == nil {
		t.Fatal("a corrupt latest pack must fail loudly, not fall back silently")
	}
}

func TestLoadLatestChecksFileNameVersion(t *testing.T) {
	dir := t.TempDir()

	// buildGood is version 5, but the file claims to be 9
	if err := os.WriteFile(filepath.Join(dir, "data-9.lpspack"), buildGood(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadLatest(dir); err == nil || !strings.Contains(err.Error(), "data-9.lpspack") {
		t.Fatalf("want a name/version mismatch error, got %v", err)
	}
}

func TestLoadDataRejectsWrongTopLevel(t *testing.T) {
	dir := t.TempDir()

	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("exclusions.json", `{}`)
	write("countries.json", `[]`)
	write("overrides.json", `[]`)

	if _, err := LoadData(dir); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"exclusions.json", "countries.json"} {
		old, _ := os.ReadFile(filepath.Join(dir, name))
		write(name, `null`)

		if _, err := LoadData(dir); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: null accepted: %v", name, err)
		}

		write(name, string(old))
	}
}
