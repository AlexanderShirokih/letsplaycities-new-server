// Command lps-pack builds data-N.lpspack: the dictionary, exclusions, countries, overrides
// and city coordinates in one versioned file.
//
//	lps-pack -dict data-82.db2 -data dictdata -cities geodata/cities-geo.tsv -out data-82.lpspack
//
// The build fails when the parts disagree, see pack.Validate. -allow-renamed lists old names
// that may stay in the dictionary while old clients, which cannot read packs, are around.
// -allow-listed does the same for states, regions and country names that match a city.
//
// Exit codes: 0 built, 2 usage or data error.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"lps/internal/geo"
	"lps/internal/pack"
)

const (
	exitOK    = 0
	exitError = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lps-pack", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dictPath := fs.String("dict", "", "dictionary (data-N.db2)")
	dataDir := fs.String("data", "", "directory with exclusions.json, countries.json, overrides.json")
	citiesPath := fs.String("cities", "", "coordinates table (cities-geo.tsv)")
	out := fs.String("out", "", "file to write (data-N.lpspack)")
	allowRenamed := fs.String("allow-renamed", "", "comma-separated old names from renamed that may stay in the dictionary")
	allowListed := fs.String("allow-listed", "", "comma-separated states, regions and country names that may match a dictionary city")

	if err := fs.Parse(args); err != nil {
		return exitError
	}

	if *dictPath == "" || *dataDir == "" || *citiesPath == "" || *out == "" || fs.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, "usage: lps-pack -dict data-N.db2 -data dictdata -cities cities-geo.tsv -out data-N.lpspack [-allow-renamed a,b] [-allow-listed a,b]")

		return exitError
	}

	allow := pack.Allow{Renamed: split(*allowRenamed), Listed: split(*allowListed)}

	if err := build(*dictPath, *dataDir, *citiesPath, *out, allow, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "lps-pack:", err)

		return exitError
	}

	return exitOK
}

func split(s string) []string {
	if s == "" {
		return nil
	}

	return strings.Split(s, ",")
}

func build(dictPath, dataDir, citiesPath, out string, allow pack.Allow, stdout io.Writer) error {
	raw, err := os.ReadFile(dictPath)
	if err != nil {
		return err
	}

	data, err := pack.LoadData(dataDir)
	if err != nil {
		return err
	}

	table, err := geo.LoadTable(citiesPath)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := pack.Build(&buf, raw, table, data, allow); err != nil {
		return err
	}

	built := buf.Bytes()

	// Read it back the way the server will, before anything is replaced.
	p, err := pack.Parse(built)
	if err != nil {
		return err
	}

	if err := replaceFile(out, built); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stdout, "%s: version %d, %d cities, %d bytes\n", out, p.Manifest.Version, len(p.Geo), len(built))

	return nil
}

// replaceFile writes b to a temporary file next to path and renames it over path, so a failure
// never leaves a half-written or missing file.
func replaceFile(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".lps-pack-*.tmp")
	if err != nil {
		return err
	}

	tmp := f.Name()

	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Chmod(tmp, 0o644)
	}

	if err == nil {
		err = os.Rename(tmp, path)
	}

	if err != nil {
		_ = os.Remove(tmp)
	}

	return err
}
