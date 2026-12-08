package game

import (
	"testing"
	"time"

	"lps/internal/geo"
)

// Cities of the route tests. "нигде" is not in the index.
var routePoints = map[string]geo.Point{
	"москва": {Lat: 55.7558, Lon: 37.6173},
	"анапа":  {Lat: 44.8950, Lon: 37.3167},
	"абакан": {Lat: 53.7156, Lon: 91.4292},
	"тверь":  {Lat: 56.8587, Lon: 35.9176},
	"рязань": {Lat: 54.6269, Lon: 39.6916},
}

func routeIndex(t *testing.T) *geo.Index {
	t.Helper()

	names := []string{"москва", "анапа", "абакан", "тверь", "рязань"}
	d := buildDict(t, names...)
	pts := make([]geo.Point, len(d.Cities()))

	for i, c := range d.Cities() {
		pts[i] = routePoints[c.Name]
	}

	idx, err := geo.NewIndex(d, d.Version, pts)
	if err != nil {
		t.Fatal(err)
	}

	return idx
}

func km(a, b string) int { return geo.DistanceKm(routePoints[a], routePoints[b]) }

func TestRouteRulesKilometers(t *testing.T) {
	r := newRouteRules(routeIndex(t), 1, 2)

	if got := r.Accepted(1, "москва"); got != 0 {
		t.Errorf("first city: %d km, want 0", got)
	}

	if got, want := r.Accepted(2, "анапа"), km("москва", "анапа"); got != want || want == 0 {
		t.Errorf("second city: %d km, want %d", got, want)
	}

	// a city without a point brings 0 km and keeps the start of the next leg
	if got := r.Accepted(1, "нигде"); got != 0 {
		t.Errorf("city without a point: %d km", got)
	}

	if got, want := r.Accepted(2, "абакан"), km("анапа", "абакан"); got != want {
		t.Errorf("after a city without a point: %d km, want %d", got, want)
	}

	_, score := r.Result()
	if score[1] != 0 || score[2] != km("москва", "анапа")+km("анапа", "абакан") {
		t.Errorf("km %v", score)
	}
}

func TestRouteRulesSkipCountsAsMove(t *testing.T) {
	r := newRouteRules(routeIndex(t), 1, 2)

	r.Accepted(1, "москва")
	r.Skipped(2)

	if got, want := r.Accepted(1, "анапа"), km("москва", "анапа"); got != want {
		t.Errorf("a skip must not change the last city: %d km, want %d", got, want)
	}

	if !r.Timeout(1) {
		t.Error("route timeout must skip")
	}
}

func TestRouteRulesOverAfterThirtyMoves(t *testing.T) {
	r := newRouteRules(routeIndex(t), 1, 2)

	for i := range 2 * movesPerPlayer {
		if r.Over() {
			t.Fatalf("over after %d moves", i)
		}

		if i%2 == 0 {
			r.Accepted(1, "москва")
		} else {
			r.Skipped(2)
		}
	}

	if !r.Over() {
		t.Fatal("not over after 30 moves")
	}
}

func TestRouteRulesResult(t *testing.T) {
	idx := routeIndex(t)

	tests := []struct {
		name   string
		play   func(r *routeRules)
		loser  int64
		scores [2]int
	}{
		{"first wins", func(r *routeRules) { r.Accepted(2, "москва"); r.Accepted(1, "анапа") }, 2, [2]int{km("москва", "анапа"), 0}},
		{"second wins", func(r *routeRules) { r.Accepted(1, "москва"); r.Accepted(2, "анапа") }, 1, [2]int{0, km("москва", "анапа")}},
		{"draw", func(r *routeRules) { r.Skipped(1); r.Skipped(2) }, 0, [2]int{0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRouteRules(idx, 1, 2)
			tt.play(r)

			loser, score := r.Result()
			if loser != tt.loser || score[1] != tt.scores[0] || score[2] != tt.scores[1] {
				t.Errorf("loser %d, km %v; want %d, %v", loser, score, tt.loser, tt.scores)
			}
		})
	}
}

func TestClassicRulesChangeNothing(t *testing.T) {
	var r Rules = classicRules{}

	if r.Accepted(1, "москва") != 0 || r.Timeout(1) || r.Over() {
		t.Error("classic rules must not score, skip or end the game")
	}

	if loser, score := r.Result(); loser != 0 || score != nil {
		t.Errorf("result %d %v", loser, score)
	}
}

type routeFixture struct {
	*fixture
	idx *geo.Index
}

func newRouteFixture(t *testing.T) *routeFixture {
	t.Helper()

	idx := routeIndex(t)
	f := &fixture{
		starter: &fakeSeat{id: starterID},
		invited: &fakeSeat{id: invitedID},
		clk:     NewFakeClock(time.Unix(1000, 0)),
	}
	f.room = NewRoom(7, f.starter, f.invited,
		Opponent{ID: starterID, Name: "A", Friendship: FriendshipNone},
		Opponent{ID: invitedID, Name: "B", Friendship: FriendshipNone},
		buildDict(t, "москва", "анапа", "абакан", "тверь", "рязань"),
		moveTime, f.clk, func(_ int64, move int) { f.timers = append(f.timers, move) },
		WithRules(newRouteRules(idx, starterID, invitedID)))
	f.room.Start()

	return &routeFixture{fixture: f, idx: idx}
}

func (f *routeFixture) timeout() bool { return f.room.Timer(f.room.move) }

func TestRouteRoomStart(t *testing.T) {
	f := newRouteFixture(t)

	for _, s := range []*fakeSeat{f.starter, f.invited} {
		m := s.last(t)
		if m["variant"] != "route" || m["movesPerPlayer"] != float64(15) {
			t.Errorf("match: %v", m)
		}
	}
}

func TestRouteRoomWordCarriesKm(t *testing.T) {
	f := newRouteFixture(t)

	f.room.Word(starterID, "москва")

	if m := f.invited.last(t); m["km"] != float64(0) || m["status"] != "accepted" {
		t.Fatalf("first word: %v", m)
	}

	f.room.Word(invitedID, "анапа")

	if m := f.starter.last(t); m["km"] != float64(km("москва", "анапа")) || m["by"] != float64(invitedID) {
		t.Fatalf("second word: %v", m)
	}

	f.room.Word(invitedID, "анапа") // not the turn: rejections carry no km

	if m := f.invited.last(t); m["status"] != WordNotYourTurn || m["km"] != nil {
		t.Fatalf("rejection: %v", m)
	}
}

func TestRouteRoomTimeoutSkips(t *testing.T) {
	f := newRouteFixture(t)

	f.room.Word(starterID, "москва")

	if f.timeout() {
		t.Fatal("route timeout finished the game")
	}

	for _, s := range []*fakeSeat{f.starter, f.invited} {
		if m := s.last(t); m["type"] != "skip" || m["by"] != float64(invitedID) {
			t.Fatalf("seat %d: %v", s.id, m)
		}
	}

	// the letter is unchanged and the turn went to the starter; the timer runs again
	f.room.Word(starterID, "абакан")
	wordMsg(t, f.invited, starterID, "абакан", WordAccepted)

	before := len(f.timers)
	f.clk.Advance(moveTime)

	if len(f.timers) != before+1 {
		t.Fatalf("timer was not re-armed: %v", f.timers)
	}
}

func TestRouteRoomStaleTimerIgnored(t *testing.T) {
	f := newRouteFixture(t)

	stale := f.room.move
	f.room.Word(starterID, "москва")

	if f.room.Timer(stale) {
		t.Fatal("stale timer finished the game")
	}

	if m := f.invited.last(t); m["type"] == "skip" {
		t.Fatal("stale timer skipped a move")
	}
}

func TestRouteRoomCompletesAfterThirtyMoves(t *testing.T) {
	f := newRouteFixture(t)

	f.room.Word(starterID, "москва")
	f.room.Word(invitedID, "анапа")
	f.room.Word(starterID, "абакан")

	for i := 3; i < 2*movesPerPlayer; i++ {
		if over := f.timeout(); over != (i == 2*movesPerPlayer-1) {
			t.Fatalf("move %d: finished %v", i+1, over)
		}
	}

	m := f.invited.last(t)
	if m["type"] != "gameOver" || m["reason"] != "routeCompleted" {
		t.Fatalf("gameOver: %v", m)
	}

	// starter: москва 0 + абакан from анапа; invited: анапа from москва
	s, i := km("анапа", "абакан"), km("москва", "анапа")
	wantLoser := float64(invitedID)

	if i > s {
		wantLoser = float64(starterID)
	}

	score := m["km"].(map[string]any)
	if m["loser"] != wantLoser || score["1"] != float64(s) || score["2"] != float64(i) {
		t.Fatalf("gameOver: %v (starter %d km, invited %d km)", m, s, i)
	}

	res, rec := f.room.Result()
	if !rec || res.Words != 3 || res.Variant != "route" {
		t.Fatalf("result: %+v %v", res, rec)
	}

	f.room.Word(starterID, "тверь") // finished: ignored
	f.clk.Advance(10 * moveTime)

	if got := f.invited.last(t); got["type"] != "gameOver" {
		t.Fatalf("a finished room spoke: %v", got)
	}
}

func TestRouteRoomLastWordCompletes(t *testing.T) {
	f := newRouteFixture(t)

	f.room.Word(starterID, "москва")

	for i := 1; i < 2*movesPerPlayer-1; i++ {
		f.timeout()
	}

	// the 30th move is a word of the invited player
	f.room.Word(invitedID, "анапа")

	if m := f.starter.last(t); m["type"] != "gameOver" || m["reason"] != "routeCompleted" {
		t.Fatalf("got %v", f.starter.last(t))
	}

	if n := len(f.clk.timers); n != 0 {
		t.Fatalf("%d timers still armed", n)
	}
}

func TestRouteRoomDraw(t *testing.T) {
	f := newRouteFixture(t)

	for range 2 * movesPerPlayer {
		f.timeout()
	}

	m := f.starter.last(t)
	if m["reason"] != "routeCompleted" || m["loser"] != float64(0) {
		t.Fatalf("draw: %v", m)
	}
}

func TestRouteRoomSurrenderCarriesKm(t *testing.T) {
	f := newRouteFixture(t)

	f.room.Word(starterID, "москва")
	f.room.Word(invitedID, "анапа")
	f.room.Leave(starterID, ReasonSurrender)

	m := f.invited.last(t)
	if m["reason"] != "surrender" || m["loser"] != float64(starterID) {
		t.Fatalf("got %v", m)
	}

	if score, _ := m["km"].(map[string]any); score["2"] != float64(km("москва", "анапа")) {
		t.Fatalf("km: %v", m["km"])
	}
}

func TestClassicRoomTimeoutStillLoses(t *testing.T) {
	f := newFixture(t)

	f.room.Word(starterID, "москва")

	if !f.room.Timer(f.room.move) {
		t.Fatal("classic timeout must finish the game")
	}

	m := f.starter.last(t)
	if m["reason"] != "timeout" || m["loser"] != float64(invitedID) || m["km"] != nil || m["variant"] != nil {
		t.Fatalf("got %v", m)
	}
}
