package geo

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// required are the table columns LoadTable reads.
var required = []string{"name", "lat", "lon"}

// LoadTable reads cities-geo.tsv into name → point. The name, lat and lon columns are required.
func LoadTable(path string) (map[string]Point, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return nil, fmt.Errorf("%s: no header", path)
	}

	header := strings.Split(sc.Text(), "\t")

	col, err := columnIndex(header)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	table := make(map[string]Point)

	for line := 2; sc.Scan(); line++ {
		if sc.Text() == "" {
			continue
		}

		name, p, err := parseRow(sc.Text(), len(header), col)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, line, err)
		}

		if _, dup := table[name]; dup {
			return nil, fmt.Errorf("%s:%d: duplicate city %q", path, line, name)
		}

		table[name] = p
	}

	return table, sc.Err()
}

// columnIndex maps each required column to its position in header.
func columnIndex(header []string) (map[string]int, error) {
	col := make(map[string]int)

	for i, h := range header {
		col[h] = i
	}

	for _, name := range required {
		if _, ok := col[name]; !ok {
			return nil, fmt.Errorf("header has no %q column", name)
		}
	}

	return col, nil
}

func parseRow(row string, width int, col map[string]int) (string, Point, error) {
	f := strings.Split(row, "\t")
	if len(f) != width {
		return "", Point{}, fmt.Errorf("want %d columns, got %d", width, len(f))
	}

	lat, err := strconv.ParseFloat(f[col["lat"]], 64)
	if err != nil {
		return "", Point{}, fmt.Errorf("lat: %w", err)
	}

	lon, err := strconv.ParseFloat(f[col["lon"]], 64)
	if err != nil {
		return "", Point{}, fmt.Errorf("lon: %w", err)
	}

	return f[col["name"]], Point{Lat: lat, Lon: lon}, nil
}
