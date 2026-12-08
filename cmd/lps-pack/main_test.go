package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"lps/internal/pack"
)

const (
	dictPath   = "../../testdata/dict/data-82.db2"
	dataDir    = "../../dictdata"
	citiesPath = "../../geodata/cities-geo.tsv"
)

// allowListed are state and country names that still have a city entry in dictionary v82.
const allowListed = "аризона,делавэр,калифорния,монтана,пенсильвания,флорида,белиз"

func TestBuildRealPack(t *testing.T) {
	out := filepath.Join(t.TempDir(), "data-82.lpspack")

	var stdout, stderr bytes.Buffer

	code := run([]string{
		"-dict", dictPath, "-data", dataDir, "-cities", citiesPath, "-out", out,
		"-allow-renamed", "нур-султан", "-allow-listed", allowListed,
	}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}

	p, err := pack.LoadLatest(filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}

	if p.Manifest.Version != 82 || !p.Dict.Contains("астана") {
		t.Fatalf("%+v", p.Manifest)
	}
}

func TestRenamedInDictionaryFailsWithoutAllow(t *testing.T) {
	var stderr bytes.Buffer

	code := run([]string{
		"-dict", dictPath, "-data", dataDir, "-cities", citiesPath, "-out", filepath.Join(t.TempDir(), "x.lpspack"),
	}, &bytes.Buffer{}, &stderr)

	if code != exitError || !strings.Contains(stderr.String(), `renamed "нур-султан" is in the dictionary`) {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

func TestUsage(t *testing.T) {
	if code := run(nil, &bytes.Buffer{}, &bytes.Buffer{}); code != exitError {
		t.Fatal(code)
	}
}
