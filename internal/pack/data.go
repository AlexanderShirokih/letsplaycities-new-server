// Package pack builds and reads data-N.lpspack: the dictionary together with the exclusion
// lists, countries, country overrides and city coordinates that define which words the game
// accepts.
package pack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Exclusions are the words that need a special answer instead of being accepted or
// rejected as unknown. Message texts live in the client, the pack carries only data.
type Exclusions struct {
	// Renamed maps an old city name to its current name.
	Renamed map[string]string `json:"renamed"`
	// Incomplete maps a partial name to the full one.
	Incomplete map[string]string `json:"incomplete"`
	// NotACity maps a name to the reason it is not a city.
	NotACity map[string]string `json:"notACity"`
	// Region lists historical or geographic regions.
	Region []string `json:"region"`
	// Alternative maps a name to its second spelling; only one of them is usable per game.
	Alternative map[string]string `json:"alternative"`
	// States lists US states, which are not accepted as cities.
	States []string `json:"states"`
}

// Country is an entry of countries.json.
type Country struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// HasSiblingCity is set when a city of the same name exists, so the name is a valid answer.
	HasSiblingCity bool `json:"hasSiblingCity,omitempty"`
}

// Data are the hand-maintained parts of a pack.
type Data struct {
	Exclusions Exclusions
	Countries  []Country
	// Overrides is overrides.json, passed through verbatim.
	Overrides []byte
}

// LoadData reads exclusions.json, countries.json and overrides.json from dir.
func LoadData(dir string) (Data, error) {
	var d Data

	if err := readJSON(filepath.Join(dir, "exclusions.json"), '{', &d.Exclusions); err != nil {
		return Data{}, err
	}

	if err := readJSON(filepath.Join(dir, "countries.json"), '[', &d.Countries); err != nil {
		return Data{}, err
	}

	raw, err := os.ReadFile(filepath.Join(dir, "overrides.json"))
	if err != nil {
		return Data{}, err
	}

	if !json.Valid(raw) {
		return Data{}, fmt.Errorf("%s: invalid JSON", filepath.Join(dir, "overrides.json"))
	}

	d.Overrides = raw

	return d, nil
}

// readJSON decodes a file whose top level must start with open: an object or a list, not null.
func readJSON(path string, open byte, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] != open {
		return fmt.Errorf("%s: want JSON starting with %q", path, open)
	}

	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return nil
}
