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

// Allow lists names that are knowingly kept in the dictionary although an exclusion rejects
// them. Both lists are transitional and shrink as the dictionary is cleaned up.
type Allow struct {
	// Renamed are old names from Exclusions.Renamed that stay in the dictionary until old
	// clients, which do not read packs, are gone.
	Renamed []string
	// Listed are states, regions and country names that match a dictionary city; clients
	// reject them as exclusions, so the city entries are unreachable.
	Listed []string
}

// Validate checks that the parts of a pack agree with each other and returns every problem
// found, joined.
func Validate(d *dict.Dictionary, table map[string]geo.Point, data Data, allow Allow) error {
	var errs []error

	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	ex := data.Exclusions

	for _, name := range sortedKeys(ex.Renamed) {
		target := ex.Renamed[name]

		if !d.Contains(target) {
			bad("renamed %q: target %q is not in the dictionary", name, target)
		}

		if d.Contains(name) && !slices.Contains(allow.Renamed, name) {
			bad("renamed %q is in the dictionary (list it in -allow-renamed during the transition)", name)
		}
	}

	for _, name := range allow.Renamed {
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

	listed := func(name string) bool { return d.Contains(name) && !slices.Contains(allow.Listed, name) }

	for _, name := range allow.Listed {
		if !d.Contains(name) {
			bad("allow-listed %q is not in the dictionary", name)
		}
	}

	for _, name := range ex.States {
		if listed(name) {
			bad("state %q is in the dictionary", name)
		}
	}

	for _, name := range ex.Region {
		if listed(name) {
			bad("region %q is in the dictionary", name)
		}
	}

	known := make(map[int]bool, len(data.Countries))

	for _, c := range data.Countries {
		// ids repeat (aliases of one country) and 0 is "unknown", so only the name is checked
		if c.Name == "" {
			bad("countries.json: entry with id %d has no name", c.ID)
		}

		known[c.ID] = true

		if !c.HasSiblingCity && listed(strings.ToLower(c.Name)) {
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

	errs = append(errs, checkOverrides(data.Overrides, known)...)

	return errors.Join(errs...)
}

// checkOverrides checks overrides.json the way the client reads it: a list of objects, each with
// an integer target (a country id), a list of locales and a list of city names.
func checkOverrides(raw []byte, countries map[int]bool) []error {
	var groups []*struct {
		Target  *int      `json:"target"`
		Locales *[]string `json:"locales"`
		Cities  *[]string `json:"cities"`
	}

	if err := json.Unmarshal(raw, &groups); err != nil || groups == nil {
		return []error{fmt.Errorf("overrides.json: want a list of objects with target, locales and cities: %v", err)}
	}

	var errs []error

	for i, g := range groups {
		switch {
		case g == nil || g.Target == nil || g.Locales == nil || g.Cities == nil:
			errs = append(errs, fmt.Errorf("overrides.json: entry %d needs target, locales and cities", i))
		case !countries[*g.Target]:
			errs = append(errs, fmt.Errorf("overrides.json: entry %d: target %d is not in countries.json", i, *g.Target))
		}
	}

	return errs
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
