package geo_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"

	"lps/internal/dict"
	"lps/internal/geo"
)

func loadV81(t *testing.T) (*dict.Dictionary, []geo.Point) {
	t.Helper()

	df, err := os.Open("../../testdata/dict/data-81.db2")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = df.Close() }()

	d, err := dict.Parse(df)
	if err != nil {
		t.Fatal(err)
	}

	gf, err := os.Open("../../testdata/dict/geo-81.bin")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = gf.Close() }()

	_, pts, err := geo.Read(gf)
	if err != nil {
		t.Fatal(err)
	}

	return d, pts
}

// The pairs are the ones of the client's distance_test.dart.
func TestDistanceKm(t *testing.T) {
	d, pts := loadV81(t)

	idx, err := geo.NewIndex(d, d.Version, pts)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		a, b string
		km   int
	}{
		{"любек", "кадис", 2329},
		{"кадис", "сегед", 2441},
		{"сегед", "дамаск", 1969},
		{"дамаск", "кум", 1348},
		{"кум", "магнитогорск", 2181},
		{"сантьяго", "осака", 17609},
		{"москва", "санкт-петербург", 634},
	} {
		a, okA := idx.Point(tc.a)
		b, okB := idx.Point(tc.b)

		if !okA || !okB {
			t.Fatalf("%s or %s has no point", tc.a, tc.b)
		}

		got := geo.DistanceKm(a, b)
		if math.Abs(float64(got-tc.km)) > float64(tc.km)*0.01 {
			t.Errorf("%s - %s = %d km, want about %d", tc.a, tc.b, got, tc.km)
		}
	}
}

func TestDistanceToItselfIsZero(t *testing.T) {
	p := geo.Point{Lat: 10, Lon: 20}

	if got := geo.DistanceKm(p, p); got != 0 {
		t.Fatalf("got %d", got)
	}
}

func TestNewIndexRejectsMismatch(t *testing.T) {
	d, pts := loadV81(t)

	if _, err := geo.NewIndex(d, d.Version+1, pts); err == nil {
		t.Error("foreign version accepted")
	}

	if _, err := geo.NewIndex(d, d.Version, pts[1:]); err == nil {
		t.Error("wrong count accepted")
	}
}

func TestNewIndexLastDuplicateWins(t *testing.T) {
	var buf bytes.Buffer

	_ = binary.Write(&buf, binary.BigEndian, uint16(0xFED0))
	_ = binary.Write(&buf, binary.BigEndian, uint16(1))
	_ = binary.Write(&buf, binary.BigEndian, uint32(7))
	_ = binary.Write(&buf, binary.BigEndian, uint32(2))

	for range 2 {
		buf.Write([]byte{3, 0, 0, 0, 'a', 'b', 'c'})
	}

	buf.Write([]byte{7, 0, 0, 0, '2', 'a', 'b', 'c', 'd', 'e', 'f'})

	d, err := dict.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}

	pts := []geo.Point{{Lat: 1, Lon: 1}, {Lat: 2, Lon: 2}}

	idx, err := geo.NewIndex(d, 7, pts)
	if err != nil {
		t.Fatal(err)
	}

	if p, ok := idx.Point("abc"); !ok || p != pts[1] {
		t.Fatalf("got %+v %v, want the last record", p, ok)
	}
}
