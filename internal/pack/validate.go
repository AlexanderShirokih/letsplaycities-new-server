package pack

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"lps/internal/dict"
	"lps/internal/geo"
)

// Validate checks that the parts of a pack agree with each other and returns every problem
// found, joined. allowRenamed lists old names from Renamed that may stay in the dictionary
// until old clients, which do not read packs, are gone.
func Validate(d *dict.Dictionary, table map[string]geo.Point, data Data, allowRenamed []string) error {
	var errs []error

	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	ex := data.Exclusions

	for _, name := range sortedKeys(ex.Renamed) {
		target := ex.Renamed[name]

		if !d.Contains(target) {
			bad("renamed %q: target %q is not in the dictionary", name, target)
		}

		if d.Contains(name) && !slices.Contains(allowRenamed, name) {
			bad("renamed %q is in the dictionary (list it in -allow-renamed during the transition)", name)
		}
	}

	for _, name := range allowRenamed {
		if _, ok := ex.Renamed[name]; !ok || !d.Contains(name) {
			bad("allow-renamed %q is not in the dictionary or not in renamed", name)
		}
	}

	for _, name := range sortedKeys(ex.Incomplete) {
		if target := ex.Incomplete[name]; !d.Contains(target) {
			bad("incomplete %q: target %q is not in the dictionary", name, target)
		}
	}

	// An alternative pair is two spellings of one city: a spelling absent from the dictionary
	// is fine as long as the other one is there.
	for _, name := range sortedKeys(ex.Alternative) {
		if target := ex.Alternative[name]; !d.Contains(name) && !d.Contains(target) {
			bad("alternative %q: neither %q nor %q is in the dictionary", name, name, target)
		}
	}

	for _, name := range ex.States {
		if d.Contains(name) {
			bad("state %q is in the dictionary", name)
		}
	}

	for _, name := range ex.Region {
		if d.Contains(name) {
			bad("region %q is in the dictionary", name)
		}
	}

	known := make(map[int]bool, len(data.Countries))

	for _, c := range data.Countries {
		known[c.ID] = true

		if !c.HasSiblingCity && d.Contains(strings.ToLower(c.Name)) {
			bad("country %q is in the dictionary (set hasSiblingCity if it is a real city too)", c.Name)
		}
	}

	for _, c := range d.Cities() {
		if _, ok := table[c.Name]; !ok {
			bad("city %q has no coordinates", c.Name)
		}

		if !known[int(c.Country)] {
			bad("city %q: country %d is not in countries.json", c.Name, c.Country)
		}
	}

	errs = append(errs, duplicates(ex)...)

	if !json.Valid(data.Overrides) {
		bad("overrides.json: invalid JSON")
	}

	return errors.Join(errs...)
}

// duplicates reports names listed in more than one exclusion section.
func duplicates(ex Exclusions) []error {
	sections := []struct {
		name  string
		names []string
	}{
		{"renamed", sortedKeys(ex.Renamed)},
		{"incomplete", sortedKeys(ex.Incomplete)},
		{"notACity", sortedKeys(ex.NotACity)},
		{"region", ex.Region},
		{"alternative", sortedKeys(ex.Alternative)},
		{"states", ex.States},
	}

	var errs []error

	seen := map[string]string{}

	for _, s := range sections {
		for _, n := range s.names {
			if prev, ok := seen[n]; ok {
				errs = append(errs, fmt.Errorf("%q is in both %s and %s", n, prev, s.name))

				continue
			}

			seen[n] = s.name
		}
	}

	return errs
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}
