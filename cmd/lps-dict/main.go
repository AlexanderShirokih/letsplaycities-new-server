// Command lps-dict writes a new dictionary version with the listed cities dropped and added.
//
//	lps-dict -in data-80.db2 -drop drop.tsv -add add.tsv -version 81 -out data-81.db2
//
// The drop file holds one city per line: the name, optionally followed by tab-separated notes.
// Every dropped city must exist in -in.
// The add file holds one city per line: name, country code and difficulty, tab-separated,
// optionally followed by notes. An added city must not exist in -in unless it is also dropped.
// At least one of -drop and -add is required.
// In both files empty lines and lines starting with # are skipped.
//
// Exit codes: 0 written, 2 usage or data error.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"lps/internal/dict"
)

const (
	exitOK    = 0
	exitError = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lps-dict", flag.ContinueOnError)
	fs.SetOutput(stderr)

	in := fs.String("in", "", "source dictionary (data-N.db2)")
	drop := fs.String("drop", "", "cities to remove, one per line")
	add := fs.String("add", "", "cities to add: name, country, difficulty per line")
	version := fs.Uint("version", 0, "version of the new dictionary, greater than the source")
	out := fs.String("out", "", "file to write (data-M.db2)")

	if err := fs.Parse(args); err != nil {
		return exitError
	}

	if *in == "" || (*drop == "" && *add == "") || *version == 0 || *out == "" || fs.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, "usage: lps-dict -in data-N.db2 [-drop drop.tsv] [-add add.tsv] -version M -out data-M.db2")

		return exitError
	}

	if err := rewrite(*in, *drop, *add, uint32(*version), *out, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "lps-dict:", err)

		return exitError
	}

	return exitOK
}

func rewrite(in, dropPath, addPath string, version uint32, out string, stdout io.Writer) error {
	d, err := load(in)
	if err != nil {
		return err
	}

	if int(version) <= d.Version {
		return fmt.Errorf("version %d must be greater than %d", version, d.Version)
	}

	drop, err := readDrop(dropPath)
	if err != nil {
		return err
	}

	added, err := readAdd(addPath)
	if err != nil {
		return err
	}

	kept, err := merge(d, drop, added)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := dict.Write(&buf, version, kept); err != nil {
		return err
	}

	if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stdout, "%s: v%d, %d cities (%d dropped, %d added)\n", out, version, len(kept), len(drop), len(added))

	return nil
}

// merge returns the cities of d without drop, followed by added.
func merge(d *dict.Dictionary, drop map[string]bool, added []dict.City) ([]dict.City, error) {
	var unknown, present []string

	for name := range drop {
		if !d.Contains(name) {
			unknown = append(unknown, name)
		}
	}

	if len(unknown) > 0 {
		return nil, fmt.Errorf("not in the dictionary: %s", strings.Join(unknown, ", "))
	}

	for _, c := range added {
		if d.Contains(c.Name) && !drop[c.Name] {
			present = append(present, c.Name)
		}
	}

	if len(present) > 0 {
		return nil, fmt.Errorf("already in the dictionary: %s", strings.Join(present, ", "))
	}

	var kept []dict.City

	for _, c := range d.Cities() {
		if !drop[c.Name] {
			kept = append(kept, c)
		}
	}

	return append(kept, added...), nil
}

func load(path string) (*dict.Dictionary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	return dict.Parse(f)
}

func readDrop(path string) (map[string]bool, error) {
	drop := make(map[string]bool)

	err := readLines(path, func(fields []string) error {
		drop[fields[0]] = true

		return nil
	})

	return drop, err
}

func readAdd(path string) ([]dict.City, error) {
	var (
		cities []dict.City
		seen   = make(map[string]bool)
	)

	err := readLines(path, func(fields []string) error {
		if len(fields) < 3 {
			return fmt.Errorf("%q: want name, country and difficulty", fields[0])
		}

		country, err := strconv.ParseUint(strings.TrimSpace(fields[1]), 10, 16)
		if err != nil {
			return fmt.Errorf("%q: country: %w", fields[0], err)
		}

		diff, err := strconv.ParseUint(strings.TrimSpace(fields[2]), 10, 8)
		if err != nil {
			return fmt.Errorf("%q: difficulty: %w", fields[0], err)
		}

		if fields[0] != strings.ToLower(fields[0]) {
			return fmt.Errorf("%q: names are lower case", fields[0])
		}

		if seen[fields[0]] {
			return fmt.Errorf("%q: listed twice", fields[0])
		}

		seen[fields[0]] = true
		cities = append(cities, dict.City{Name: fields[0], Country: uint16(country), Diff: uint8(diff)})

		return nil
	})

	return cities, err
}

// readLines calls fn with the tab-separated fields of each line, the name trimmed.
// An empty path reads as an empty file.
func readLines(path string, fn func(fields []string) error) error {
	if path == "" {
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)

	for sc.Scan() {
		fields := strings.Split(sc.Text(), "\t")

		fields[0] = strings.TrimSpace(fields[0])
		if fields[0] == "" || strings.HasPrefix(fields[0], "#") {
			continue
		}

		if err := fn(fields); err != nil {
			return err
		}
	}

	return sc.Err()
}
