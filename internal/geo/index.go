package geo

import (
	"fmt"
	"math"

	"lps/internal/dict"
)

const earthRadiusKm = 6371.0

// DistanceKm is the great-circle (haversine) distance between a and b in whole kilometers.
func DistanceKm(a, b Point) int {
	const rad = math.Pi / 180

	lat1, lat2 := a.Lat*rad, b.Lat*rad
	dLat, dLon := lat2-lat1, (b.Lon-a.Lon)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(lat1)*math.Cos(lat2)*math.Pow(math.Sin(dLon/2), 2)

	return int(math.Round(2 * earthRadiusKm * math.Asin(math.Sqrt(h))))
}

// Index maps a city name to its point.
type Index struct {
	at map[string]Point
}

// NewIndex builds an Index from the dictionary and the points of geo.bin, which are in the order of
// d.Cities(). geoVersion is the dictionary version recorded in geo.bin. A name repeated in the
// dictionary takes the last record, as the client does.
func NewIndex(d *dict.Dictionary, geoVersion int, pts []Point) (*Index, error) {
	if geoVersion != d.Version {
		return nil, fmt.Errorf("geo: points are for dictionary v%d, dictionary is v%d", geoVersion, d.Version)
	}

	cities := d.Cities()
	if len(pts) != len(cities) {
		return nil, fmt.Errorf("geo: %d points for %d cities", len(pts), len(cities))
	}

	at := make(map[string]Point, len(cities))
	for i, c := range cities {
		at[c.Name] = pts[i]
	}

	return &Index{at: at}, nil
}

// Point returns the point of the city, if it has one.
func (x *Index) Point(name string) (Point, bool) {
	p, ok := x.at[name]

	return p, ok
}

// Len is the number of cities with a point.
func (x *Index) Len() int { return len(x.at) }
