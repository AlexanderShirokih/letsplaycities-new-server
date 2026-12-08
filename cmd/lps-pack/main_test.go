package main

import (
	"bytes"
	"os"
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

func TestFailedBuildKeepsExistingPack(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "data-82.lpspack")

	if err := os.WriteFile(out, []byte("the good pack"), 0o600); err != nil {
		t.Fatal(err)
	}

	// no -allow-renamed: validation fails
	code := run([]string{"-dict", dictPath, "-data", dataDir, "-cities", citiesPath, "-out", out}, &bytes.Buffer{}, &bytes.Buffer{})

	got, err := os.ReadFile(out)
	if code != exitError || err != nil || string(got) != "the good pack" {
		t.Fatalf("exit %d, file %q, %v", code, got, err)
	}

	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("temporary files left: %v", entries)
	}
}

// TestMakefileAllowLists keeps the allow lists of `make pack N=82` equal to the ones the tests use.
func TestMakefileAllowLists(t *testing.T) {
	mk, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}

	want := "ALLOW_82 = -allow-renamed нур-султан -allow-listed " + allowListed
	if !strings.Contains(string(mk), "\n"+want+"\n") {
		t.Fatalf("Makefile has no line %q", want)
	}
}

func TestUsage(t *testing.T) {
	if code := run(nil, &bytes.Buffer{}, &bytes.Buffer{}); code != exitError {
		t.Fatal(code)
	}
}
