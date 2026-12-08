package pack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"lps/internal/dict"
	"lps/internal/geo"
)

// Format is the pack format version this code reads and writes.
const Format = 1

// File names inside a pack.
const (
	fileManifest   = "manifest.json"
	fileCities     = "cities.db2"
	fileExclusions = "exclusions.json"
	fileCountries  = "countries.json"
	fileOverrides  = "overrides.json"
	fileGeo        = "geo.bin"
)

var contentFiles = []string{fileCities, fileExclusions, fileCountries, fileOverrides, fileGeo}

var packRe = regexp.MustCompile(`^data-(\d+)\.lpspack$`)

// Manifest is manifest.json.
type Manifest struct {
	Format  int               `json:"format"`
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

// Pack is a verified, loaded pack.
type Pack struct {
	Manifest Manifest
	Dict     *dict.Dictionary
	// CitiesDB2 is cities.db2 verbatim, served to old clients.
	CitiesDB2 []byte
	// Geo holds the coordinates in the record order of Dict.Cities().
	Geo []geo.Point
	// Raw is the whole pack file and SHA256 its hex checksum.
	Raw    []byte
	SHA256 string
	// Path is where the pack was loaded from, if it came from disk.
	Path string
}

// Build validates the parts and writes a pack to w. dictRaw is a data-N.db2 file; table maps
// city names to coordinates.
func Build(w io.Writer, dictRaw []byte, table map[string]geo.Point, data Data, allow Allow) error {
	d, err := dict.Parse(bytes.NewReader(dictRaw))
	if err != nil {
		return fmt.Errorf("cities.db2: %w", err)
	}

	if err := Validate(d, table, data, allow); err != nil {
		return err
	}

	cities := d.Cities()
	pts := make([]geo.Point, len(cities))

	for i, c := range cities {
		pts[i] = table[c.Name]
	}

	var geoBuf bytes.Buffer
	if err := geo.Write(&geoBuf, uint32(d.Version), pts); err != nil {
		return err
	}

	excl, err := json.Marshal(data.Exclusions)
	if err != nil {
		return err
	}

	countries, err := json.Marshal(data.Countries)
	if err != nil {
		return err
	}

	files := map[string][]byte{
		fileCities:     dictRaw,
		fileExclusions: excl,
		fileCountries:  countries,
		fileOverrides:  data.Overrides,
		fileGeo:        geoBuf.Bytes(),
	}

	m := Manifest{Format: Format, Version: d.Version, Files: map[string]string{}}
	for name, b := range files {
		m.Files[name] = sum(b)
	}

	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}

	zw := zip.NewWriter(w)

	if err := addFile(zw, fileManifest, manifest); err != nil {
		return err
	}

	for _, name := range contentFiles {
		if err := addFile(zw, name, files[name]); err != nil {
			return err
		}
	}

	return zw.Close()
}

// addFile writes a deflated entry with a fixed timestamp so builds are reproducible.
func addFile(zw *zip.Writer, name string, b []byte) error {
	w, err := zw.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		return err
	}

	_, err = w.Write(b)

	return err
}

// GeoError reports a pack whose coordinates are unusable while everything else is verified.
// Pack carries the verified dictionary (without Geo and Raw) so a server can still play classic.
type GeoError struct {
	Err  error
	Pack *Pack
}

func (e *GeoError) Error() string { return e.Err.Error() }

func (e *GeoError) Unwrap() error { return e.Err }

// Parse verifies and loads a pack: format, the checksum of every file, and that the
// dictionary and coordinates belong to the manifest's version.
func Parse(raw []byte) (*Pack, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("pack: zip: %w", err)
	}

	files := map[string][]byte{}

	// A damaged geo.bin must not stop classic, so its problems are reported after the dictionary is verified.
	var geoReadErr error

	for _, f := range zr.File {
		b, err := readEntry(f)
		if err != nil && f.Name == fileGeo {
			geoReadErr = err

			continue
		}

		if err != nil {
			return nil, fmt.Errorf("pack: %s: %w", f.Name, err)
		}

		files[f.Name] = b
	}

	var m Manifest
	if err := json.Unmarshal(files[fileManifest], &m); err != nil {
		return nil, fmt.Errorf("pack: %s: %w", fileManifest, err)
	}

	if m.Format < 1 || m.Format > Format {
		return nil, fmt.Errorf("pack: format %d is not supported (max %d)", m.Format, Format)
	}

	for _, name := range contentFiles {
		if name == fileGeo {
			continue
		}

		b, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("pack: %s is missing", name)
		}

		if m.Files[name] != sum(b) {
			return nil, fmt.Errorf("pack: %s: sha256 mismatch", name)
		}
	}

	p := &Pack{Manifest: m, CitiesDB2: files[fileCities], Raw: raw, SHA256: sum(raw)}

	if p.Dict, err = dict.Parse(bytes.NewReader(p.CitiesDB2)); err != nil {
		return nil, fmt.Errorf("pack: %s: %w", fileCities, err)
	}

	if p.Dict.Version != m.Version {
		return nil, fmt.Errorf("pack: version mismatch: manifest %d, cities.db2 %d", m.Version, p.Dict.Version)
	}

	// From here on a problem concerns the coordinates only: the dictionary is verified.
	geoErr := func(err error) error {
		return &GeoError{Err: err, Pack: &Pack{Manifest: m, Dict: p.Dict, CitiesDB2: p.CitiesDB2}}
	}

	if geoReadErr != nil {
		return nil, geoErr(fmt.Errorf("pack: %s: %w", fileGeo, geoReadErr))
	}

	geoRaw, ok := files[fileGeo]
	if !ok {
		return nil, geoErr(fmt.Errorf("pack: %s is missing", fileGeo))
	}

	if m.Files[fileGeo] != sum(geoRaw) {
		return nil, geoErr(fmt.Errorf("pack: %s: sha256 mismatch", fileGeo))
	}

	gv, pts, err := geo.Read(bytes.NewReader(geoRaw))
	if err != nil {
		return nil, geoErr(fmt.Errorf("pack: %s: %w", fileGeo, err))
	}

	if int(gv) != m.Version {
		return nil, geoErr(fmt.Errorf("pack: version mismatch: manifest %d, geo.bin %d", m.Version, gv))
	}

	if len(pts) != len(p.Dict.Cities()) {
		return nil, geoErr(fmt.Errorf("pack: geo.bin has %d points for %d cities", len(pts), len(p.Dict.Cities())))
	}

	p.Geo = pts

	return p, nil
}

func readEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	return io.ReadAll(rc)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)

	return hex.EncodeToString(h[:])
}

// ErrNone is returned by LoadLatest when dir has no pack files.
var ErrNone = errors.New("pack: no data-N.lpspack files")

// LoadLatest loads the data-N.lpspack with the largest N in dir. A corrupt latest pack is an
// error: serving an older one silently would hide a broken deployment.
func LoadLatest(dir string) (*Pack, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	best, bestN := "", -1

	for _, e := range entries {
		m := packRe.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}

		if n, err := strconv.Atoi(m[1]); err == nil && n > bestN {
			best, bestN = e.Name(), n
		}
	}

	if bestN < 0 {
		return nil, fmt.Errorf("%w in %s", ErrNone, dir)
	}

	path := filepath.Join(dir, best)

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	p, err := Parse(raw)
	if err != nil {
		var ge *GeoError
		if errors.As(err, &ge) && ge.Pack.Manifest.Version != bestN {
			return nil, fmt.Errorf("%s: file name says version %d, manifest says %d", path, bestN, ge.Pack.Manifest.Version)
		}

		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if p.Manifest.Version != bestN {
		return nil, fmt.Errorf("%s: file name says version %d, manifest says %d", path, bestN, p.Manifest.Version)
	}

	p.Path = path

	return p, nil
}
