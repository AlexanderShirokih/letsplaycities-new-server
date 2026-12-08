package pack

import (
	"strings"
	"testing"

	"lps/internal/dict"
	"lps/internal/geo"
)

func testDict(t *testing.T, names ...string) *dict.Dictionary {
	t.Helper()

	return testDictV(t, 5, names...)
}

func testDictV(t *testing.T, version int, names ...string) *dict.Dictionary {
	t.Helper()

	var cities []dict.City
	for _, n := range names {
		cities = append(cities, dict.City{Name: n, Diff: 1, Country: 7})
	}

	var buf strings.Builder
	if err := dict.Write(&buf, uint32(version), cities); err != nil {
		t.Fatal(err)
	}

	d, err := dict.Parse(strings.NewReader(buf.String()))
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func table(names ...string) map[string]geo.Point {
	m := map[string]geo.Point{}
	for _, n := range names {
		m[n] = geo.Point{Lat: 1, Lon: 2}
	}

	return m
}

func goodData() Data {
	return Data{
		Exclusions: Exclusions{
			Renamed:     map[string]string{"старый": "москва"},
			Incomplete:  map[string]string{"ростов": "ростов-на-дону"},
			NotACity:    map[string]string{"куба": "страна"},
			Region:      []string{"урал"},
			Alternative: map[string]string{"алматы": "алма-ата"},
			States:      []string{"айдахо"},
		},
		Countries: []Country{{ID: 7, Name: "Россия"}, {ID: 8, Name: "Армения", HasSiblingCity: true}},
		Overrides: []byte("[]"),
	}
}

func goodDict(t *testing.T) *dict.Dictionary {
	return testDict(t, "москва", "ростов-на-дону", "алматы", "армения")
}

func goodTable() map[string]geo.Point {
	return table("москва", "ростов-на-дону", "алматы", "армения")
}

func TestValidateOverridesOK(t *testing.T) {
	d := goodData()
	d.Overrides = []byte(`[{"comment":"x","target":7,"locales":["ru"],"cities":["москва"]},{"target":8,"locales":[],"cities":[]}]`)

	if err := Validate(goodDict(t), goodTable(), d, Allow{}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateOK(t *testing.T) {
	if err := Validate(goodDict(t), goodTable(), goodData(), Allow{}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFailures(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(t *testing.T, d *Data, dd **dict.Dictionary, tb map[string]geo.Point)
		want   string
	}{
		{"renamed target missing", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Exclusions.Renamed["старый"] = "нигде"
		}, `renamed "старый": target "нигде" is not in the dictionary`},
		{"incomplete target missing", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Exclusions.Incomplete["ростов"] = "нигде"
		}, `incomplete "ростов": target "нигде" is not in the dictionary`},
		{"alternative neither in dict", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Exclusions.Alternative = map[string]string{"а": "б"}
		}, `alternative "а": neither "а" nor "б" is in the dictionary`},
		{"renamed old in dict", func(t *testing.T, d *Data, dd **dict.Dictionary, tb map[string]geo.Point) {
			*dd = testDict(t, "москва", "ростов-на-дону", "алматы", "армения", "старый")
			tb["старый"] = geo.Point{}
		}, `renamed "старый" is in the dictionary`},
		{"state is a city", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Exclusions.States = []string{"москва"}
		}, `state "москва" is in the dictionary`},
		{"region is a city", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Exclusions.Region = []string{"алматы"}
		}, `region "алматы" is in the dictionary`},
		{"country is a city", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Countries = append(d.Countries, Country{ID: 9, Name: "Москва"})
		}, `country "Москва" is in the dictionary`},
		{"no coordinates", func(_ *testing.T, _ *Data, _ **dict.Dictionary, tb map[string]geo.Point) {
			delete(tb, "москва")
		}, `city "москва" has no coordinates`},
		{"unknown country", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Countries = d.Countries[1:]
		}, `city "москва": country 7 is not in countries.json`},
		{"duplicate across sections", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Exclusions.Region = []string{"урал", "куба"}
		}, `"куба" is in both notACity and region`},
		{"bad overrides", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte("{")
		}, `overrides.json`},
		{"overrides object", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`{}`)
		}, `overrides.json`},
		{"overrides null", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`null`)
		}, `overrides.json`},
		{"overrides null group", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[null]`)
		}, `overrides.json`},
		{"overrides string target", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":"7","locales":["ru"],"cities":["москва"]}]`)
		}, `overrides.json`},
		{"overrides float target", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":7.5,"locales":["ru"],"cities":["москва"]}]`)
		}, `overrides.json`},
		{"overrides unknown target", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":99,"locales":["ru"],"cities":["москва"]}]`)
		}, `overrides.json`},
		{"overrides no locales", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":7,"cities":["москва"]}]`)
		}, `overrides.json`},
		{"overrides no cities", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":7,"locales":["ru"]}]`)
		}, `overrides.json`},
		{"overrides city not a string", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":7,"locales":["ru"],"cities":[1]}]`)
		}, `overrides.json`},
		{"overrides locales not a list", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Overrides = []byte(`[{"target":7,"locales":"ru","cities":["москва"]}]`)
		}, `overrides.json`},
		{"country without name", func(_ *testing.T, d *Data, _ **dict.Dictionary, _ map[string]geo.Point) {
			d.Countries = append(d.Countries, Country{ID: 9})
		}, `countries.json`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, dd, tb := goodData(), goodDict(t), goodTable()
			tc.mutate(t, &d, &dd, tb)

			err := Validate(dd, tb, d, Allow{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateAllowRenamed(t *testing.T) {
	dd := testDict(t, "москва", "ростов-на-дону", "алматы", "армения", "старый")
	tb := goodTable()
	tb["старый"] = geo.Point{}

	if err := Validate(dd, tb, goodData(), Allow{Renamed: []string{"старый"}}); err != nil {
		t.Fatal(err)
	}

	err := Validate(goodDict(t), goodTable(), goodData(), Allow{Renamed: []string{"старый"}})
	if err == nil || !strings.Contains(err.Error(), `allow-renamed "старый" is not in the dictionary`) {
		t.Fatalf("stale allow entry must fail: %v", err)
	}
}

func TestValidateAllowListed(t *testing.T) {
	d := goodData()
	d.Exclusions.States = []string{"москва"}

	if err := Validate(goodDict(t), goodTable(), d, Allow{Listed: []string{"москва"}}); err != nil {
		t.Fatal(err)
	}

	err := Validate(goodDict(t), goodTable(), goodData(), Allow{Listed: []string{"нигде"}})
	if err == nil || !strings.Contains(err.Error(), `allow-listed "нигде" is not in the dictionary`) {
		t.Fatalf("stale allow entry must fail: %v", err)
	}
}
