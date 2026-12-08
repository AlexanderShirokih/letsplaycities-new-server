package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHistoryPaging(t *testing.T) {
	s := openMem(t)
	ctx := context.Background()
	u := mkUsers(t, s, "A", "B", "C")
	a, b, c := u[0], u[1], u[2]
	base := time.UnixMilli(1700000000000)

	for i := 0; i < 120; i++ {
		opp := b
		if i%3 == 2 {
			opp = c
		}

		g := Game{StarterID: a, InvitedID: opp, StartedAt: base.Add(time.Duration(i) * time.Minute), Duration: 90 * time.Second, Words: i}
		if i%2 == 1 {
			g.StarterID, g.InvitedID = opp, a
		}

		if _, err := s.RecordGame(ctx, g); err != nil {
			t.Fatal(err)
		}
	}

	_ = s.RequestOrAcceptFriend(ctx, a, c, base)
	_ = s.RequestOrAcceptFriend(ctx, c, a, base)

	p1, next, err := s.History(ctx, a, 0, 0, 50)
	if err != nil || len(p1) != 50 || next == 0 {
		t.Fatalf("p1 %d next %d %v", len(p1), next, err)
	}

	if p1[0].Game.Words != 119 || p1[0].Game.Duration != 90*time.Second || !p1[0].Game.StartedAt.Equal(base.Add(119*time.Minute)) {
		t.Fatalf("first: %+v", p1[0].Game)
	}

	for i := 1; i < len(p1); i++ {
		if p1[i].Game.StartedAt.After(p1[i-1].Game.StartedAt) {
			t.Fatal("not newest first")
		}
	}

	p2, next, err := s.History(ctx, a, 0, next, 50)
	if err != nil || len(p2) != 50 || next == 0 {
		t.Fatalf("p2 %d next %d %v", len(p2), next, err)
	}

	p3, next, err := s.History(ctx, a, 0, next, 50)
	if err != nil || len(p3) != 20 || next != 0 {
		t.Fatalf("p3 %d next %d %v", len(p3), next, err)
	}

	for _, e := range p1 {
		if (e.Opponent.ID == c) != e.IsFriend || (e.Opponent.ID != b && e.Opponent.ID != c) {
			t.Fatalf("bad entry %+v", e)
		}
	}

	pc, next, err := s.History(ctx, a, c, 0, 50)
	if err != nil || len(pc) != 40 || next != 0 {
		t.Fatalf("with c: %d next %d %v", len(pc), next, err)
	}

	for _, e := range pc {
		if e.Opponent.ID != c {
			t.Fatal("foreign opponent")
		}
	}
}

func TestHistoryCursorOutOfOrder(t *testing.T) {
	s := openMem(t)
	ctx := context.Background()
	u := mkUsers(t, s, "A", "B")
	base := time.UnixMilli(1700000000000)
	// ids ascend while started_at is shuffled; some share started_at
	offsets := []int{5, 1, 9, 3, 3, 7, 0, 8, 2, 6, 4, 9, 1}
	want := map[int64]time.Time{}

	for _, o := range offsets {
		at := base.Add(time.Duration(o) * time.Minute)

		id, err := s.RecordGame(ctx, Game{StarterID: u[0], InvitedID: u[1], StartedAt: at})
		if err != nil {
			t.Fatal(err)
		}

		want[id] = at
	}

	var (
		got []Game
		cur int64
	)
	for pages := 0; pages < 20; pages++ {
		p, next, err := s.History(ctx, u[0], 0, cur, 4)
		if err != nil {
			t.Fatal(err)
		}

		for _, e := range p {
			got = append(got, e.Game)
		}

		if next == 0 {
			break
		}

		cur = next
	}

	if len(got) != len(offsets) {
		t.Fatalf("got %d games, want %d", len(got), len(offsets))
	}

	seen := map[int64]bool{}
	for i, g := range got {
		if seen[g.ID] || !g.StartedAt.Equal(want[g.ID]) {
			t.Fatalf("duplicate or wrong game %+v", g)
		}

		seen[g.ID] = true

		if i > 0 {
			p := got[i-1]
			if g.StartedAt.After(p.StartedAt) || (g.StartedAt.Equal(p.StartedAt) && g.ID > p.ID) {
				t.Fatalf("order broken at %d: %+v after %+v", i, g, p)
			}
		}
	}
}

func TestMigrateV1AddsVariant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lps.db")

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	v1 := strings.Replace(schema, ",\n    variant      TEXT NOT NULL DEFAULT 'classic'", "", 1)
	if v1 == schema {
		t.Fatal("schema has no variant column to strip")
	}

	for _, q := range []string{
		v1,
		`INSERT INTO users(id, name, created_at, last_seen_at) VALUES (1, 'a', 0, 0), (2, 'b', 0, 0)`,
		`INSERT INTO games(starter_id, invited_id, started_at, duration_sec, words) VALUES (1, 2, 5, 60, 7)`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %.60s", err, q)
		}
	}

	_ = db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = s.Close() }()

	hist, _, err := s.History(context.Background(), 1, 0, 0, 10)
	if err != nil {
		t.Fatal(err)
	}

	if len(hist) != 1 || hist[0].Game.Words != 7 || hist[0].Game.Variant != "classic" {
		t.Fatalf("history after migration: %+v", hist)
	}

	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != 2 {
		t.Fatalf("user_version %d, %v", v, err)
	}

	id, err := s.RecordGame(context.Background(), Game{StarterID: 1, InvitedID: 2, StartedAt: time.Unix(9, 0), Words: 3, Variant: "route"})
	if err != nil {
		t.Fatal(err)
	}

	hist, _, _ = s.History(context.Background(), 1, 0, 0, 10)
	if hist[0].Game.ID != id || hist[0].Game.Variant != "route" {
		t.Fatalf("route game: %+v", hist[0])
	}
}
