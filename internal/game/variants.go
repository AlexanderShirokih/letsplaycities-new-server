package game

import "lps/internal/geo"

// movesPerPlayer is the length of a Route game: every player makes this many moves, a move being
// an accepted city or a skip.
const movesPerPlayer = 15

// Rules is what differs between the variants of the game. The room keeps the chain of cities and
// the turn; the rules keep the score.
type Rules interface {
	// Variant is VariantClassic or VariantRoute.
	Variant() string
	// Accepted is called for every accepted city and returns the kilometers it brought.
	Accepted(by int64, city string) (km int)
	// Timeout is called when the move time of by is up. It returns true if the move is skipped,
	// false if the player loses.
	Timeout(by int64) (skip bool)
	// Skipped is called after the move of by has been skipped.
	Skipped(by int64)
	// Over reports that the game is complete after a move.
	Over() bool
	// Result returns the loser (0 is a draw) and the kilometers of every player. km is nil in the
	// variants that have none.
	Result() (loser int64, km map[int64]int)
}

// classicRules is the classic game: no score, a timeout loses, the game ends only by a loss.
type classicRules struct{}

func (classicRules) Variant() string                { return VariantClassic }
func (classicRules) Accepted(int64, string) int     { return 0 }
func (classicRules) Timeout(int64) bool             { return false }
func (classicRules) Skipped(int64)                  {}
func (classicRules) Over() bool                     { return false }
func (classicRules) Result() (int64, map[int64]int) { return 0, nil }

// routeRules is the Route game: a city brings the kilometers from the previous city, a timeout
// skips the move and the game ends after movesPerPlayer moves of each of the two players.
type routeRules struct {
	index   *geo.Index
	players [2]int64

	last  geo.Point
	known bool // last is set
	km    map[int64]int
	moves int
}

func newRouteRules(index *geo.Index, a, b int64) *routeRules {
	return &routeRules{index: index, players: [2]int64{a, b}, km: map[int64]int{a: 0, b: 0}}
}

func (*routeRules) Variant() string { return VariantRoute }

// Accepted measures from the last city that has a point. A city without a point brings 0 km and
// does not move the start of the next leg, as on the client.
func (r *routeRules) Accepted(by int64, city string) int {
	r.moves++

	p, ok := r.index.Point(city)
	if !ok {
		return 0
	}

	km := 0
	if r.known {
		km = geo.DistanceKm(r.last, p)
	}

	r.last, r.known = p, true
	r.km[by] += km

	return km
}

func (*routeRules) Timeout(int64) bool { return true }

func (r *routeRules) Skipped(int64) { r.moves++ }

func (r *routeRules) Over() bool { return r.moves >= movesPerPlayer*len(r.players) }

func (r *routeRules) Result() (int64, map[int64]int) {
	km := make(map[int64]int, len(r.km))
	for id, v := range r.km {
		km[id] = v
	}

	a, b := r.players[0], r.players[1]

	switch {
	case km[a] > km[b]:
		return b, km
	case km[a] < km[b]:
		return a, km
	}

	return 0, km
}
