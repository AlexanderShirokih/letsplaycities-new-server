package game

import (
	"bytes"
	"testing"
)

var routeFeatures = []string{FeatureRoute}

// newRouteHubFixture is a hub fixture of a server that has the geo data.
func newRouteHubFixture(t *testing.T) *hubFixture {
	t.Helper()

	f := newHubFixture(t)
	f.hub.cfg.Geo = routeIndex(t)

	return f
}

// loginNew logs in a client that sends the route feature.
func (f *hubFixture) loginNew(id int64) *fakeConn {
	c := f.connect(id)
	f.send(id, ClientMsg{Type: TypeHello, Protocol: 1, Client: "test", Features: routeFeatures})

	if got := c.last(f.t); got["type"] != TypeWelcome {
		f.t.Fatalf("user %d: want welcome, got %v", id, got)
	}

	return c
}

func (f *hubFixture) find(id int64, variant string) {
	f.send(id, ClientMsg{Type: TypeFind, Variant: variant})
}

// waitingIDs returns the ids and variants of the last waiting message of c, ok false if c got none.
func waitingList(t *testing.T, c *fakeConn) (list []waitID, ok bool) {
	t.Helper()

	for i := len(c.msgs) - 1; i >= 0; i-- {
		m := toMap(t, c.msgs[i])
		if m["type"] != TypeWaiting {
			continue
		}

		for _, p := range m["players"].([]any) {
			pm := p.(map[string]any)
			list = append(list, waitID{int64(pm["id"].(float64)), pm["variant"].(string)})
		}

		return list, true
	}

	return nil, false
}

func wantWaiting(t *testing.T, c *fakeConn, want ...waitID) {
	t.Helper()

	got, ok := waitingList(t, c)
	if !ok {
		t.Fatalf("no waiting message: %s", c.msgs)
	}

	if len(got) != len(want) {
		t.Fatalf("waiting %v, want %v", got, want)
	}

	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("waiting %v, want %v", got, want)
		}
	}
}

func TestWelcomeFeatures(t *testing.T) {
	f := newRouteHubFixture(t)

	// only a client that sent the route feature is told about it
	m := wantType(t, f.loginNew(userA), TypeWelcome)
	if got, _ := m["features"].([]any); len(got) != 1 || got[0] != FeatureRoute {
		t.Errorf("welcome: %v", m)
	}

	// an old client gets the very same welcome as before
	old := f.login(userB)
	if m := wantType(t, old, TypeWelcome); m["features"] != nil {
		t.Errorf("old client welcome: %v", m)
	}

	if bytes.Contains(old.msgs[len(old.msgs)-1], []byte("features")) {
		t.Errorf("old client welcome: %s", old.msgs[len(old.msgs)-1])
	}

	// a server without geo offers nothing
	g := newHubFixture(t)
	c := g.connect(userA)
	g.send(userA, ClientMsg{Type: TypeHello, Protocol: 1, Features: routeFeatures})

	if m := wantType(t, c, TypeWelcome); m["features"] != nil {
		t.Errorf("welcome without geo: %v", m)
	}
}

func TestFindRouteNeedsFeature(t *testing.T) {
	f := newRouteHubFixture(t)
	old := f.login(userA)

	f.find(userA, VariantRoute)
	wantError(t, old, ErrCodeInvalidState)

	// the failed find leaves the player idle: classic still works
	f.find(userA, "")
	wantType(t, old, TypeQueued)

	// a client that has the feature on a server without geo gets the same answer
	g := newHubFixture(t)
	c := g.connect(userB)
	g.send(userB, ClientMsg{Type: TypeHello, Protocol: 1, Features: routeFeatures})
	g.find(userB, VariantRoute)
	wantError(t, c, ErrCodeInvalidState)

	h := newRouteHubFixture(t)
	c = h.loginNew(userC)
	h.find(userC, "fly")
	wantError(t, c, ErrCodeBadMessage)
}

func TestRouteMatchesSameVariant(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.find(userA, VariantRoute)
	f.find(userB, VariantRoute)

	for _, c := range []*fakeConn{ca, cb} {
		m := wantType(t, c, TypeMatch)
		if m["variant"] != VariantRoute || m["movesPerPlayer"] != float64(15) {
			t.Fatalf("match: %v", m)
		}
	}

	if ca.last(t)["youStart"] != true || cb.last(t)["youStart"] != false {
		t.Fatal("the player who waited must start")
	}

	if ca.count(TypeWaiting) != 0 || cb.count(TypeWaiting) != 0 {
		t.Fatal("players of one variant must not see each other in waiting")
	}
}

func TestWaitingAcrossVariants(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.find(userA, VariantRoute)

	if ca.count(TypeWaiting) != 0 {
		t.Fatal("an empty list must not be sent first")
	}

	f.find(userB, VariantClassic)

	wantWaiting(t, ca, waitID{userB, VariantClassic})
	wantWaiting(t, cb, waitID{userA, VariantRoute})

	// B leaves: A is told that nobody waits
	f.send(userB, ClientMsg{Type: TypeCancel})
	wantWaiting(t, ca)

	if ca.count(TypeWaiting) != 2 {
		t.Fatalf("A got %d waiting messages", ca.count(TypeWaiting))
	}
}

func TestWaitingSkipsUnchangedList(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, _ := f.loginNew(userA), f.loginNew(userB)
	f.loginNew(userC)

	f.find(userA, VariantRoute)
	f.find(userB, VariantClassic)
	f.find(userC, VariantRoute) // joins A: the queues change, A's list does not matter any more

	wantType(t, ca, TypeMatch)

	if ca.count(TypeWaiting) != 1 {
		t.Fatalf("A got %d waiting messages", ca.count(TypeWaiting))
	}
}

func TestWaitingExample(t *testing.T) {
	// A (route) and B (classic) wait, C (classic) comes: B and C play, A gets an empty list
	f := newRouteHubFixture(t)
	ca := f.loginNew(userA)
	f.loginNew(userB)
	f.loginNew(userC)

	f.find(userA, VariantRoute)
	f.find(userB, VariantClassic)
	f.find(userC, VariantClassic)

	wantMatch(t, f.conns[userC], userB, false)
	wantWaiting(t, ca)
}

func TestWaitingExcludesBlocked(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)
	f.st.block(userA, userB)

	f.find(userA, VariantRoute)
	f.find(userB, VariantClassic)

	if ca.count(TypeWaiting) != 0 || cb.count(TypeWaiting) != 0 {
		t.Fatalf("blocked players listed: %s %s", ca.msgs, cb.msgs)
	}
}

func TestWaitingRebuildIsOneBatchedQuery(t *testing.T) {
	f := newRouteHubFixture(t)
	f.loginNew(userA)
	f.loginNew(userB)
	f.loginNew(userC)
	f.loginNew(userD)
	f.st.block(userA, userD)
	f.st.block(userA, userC)
	f.st.block(userB, userD)

	f.find(userA, VariantRoute)
	f.find(userB, VariantClassic)
	f.find(userC, VariantRoute)
	f.find(userD, VariantClassic)

	f.st.mu.Lock()
	rel, blk := f.st.relCalls, f.st.blockCalls
	f.st.mu.Unlock()

	for _, s := range f.hub.sessions {
		s.waitSent = nil
	}

	f.hub.waitDirty = true
	f.hub.syncWaiting()

	f.st.mu.Lock()
	defer f.st.mu.Unlock()

	if f.st.relCalls != rel || f.st.blockCalls != blk+1 {
		t.Fatalf("rebuild made %d relation and %d batched queries", f.st.relCalls-rel, f.st.blockCalls-blk)
	}
}

func TestWaitingKeepsFIFOOrder(t *testing.T) {
	f := newRouteHubFixture(t)
	ca := f.loginNew(userA)
	f.loginNew(userB)
	f.loginNew(userC)
	f.loginNew(userD)

	// B and C block each other, so both wait in the classic queue
	f.st.block(userB, userC)

	f.find(userB, VariantClassic)
	f.find(userC, VariantClassic)
	f.find(userA, VariantRoute)

	wantWaiting(t, ca, waitID{userB, VariantClassic}, waitID{userC, VariantClassic})
}

func TestPlayWithWaitingOpponent(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.find(userA, VariantRoute)
	f.find(userB, VariantClassic)

	// "Play" on B's row is a find in B's variant: the one who waited starts
	f.find(userA, VariantClassic)

	m := wantMatch(t, ca, userB, false)
	if m["variant"] != nil {
		t.Fatalf("classic match with a variant: %v", m)
	}

	wantMatch(t, cb, userA, true)
}

func TestSwitchQueueWhileSearching(t *testing.T) {
	f := newRouteHubFixture(t)
	ca := f.loginNew(userA)
	f.loginNew(userB)

	f.find(userA, VariantRoute)
	f.find(userA, VariantRoute) // same variant: still an error
	wantError(t, ca, ErrCodeInvalidState)

	f.find(userA, VariantClassic)
	wantType(t, ca, TypeQueued)

	if len(f.hub.queues[VariantRoute]) != 0 || len(f.hub.queues[VariantClassic]) != 1 {
		t.Fatalf("queues: %v", f.hub.queues)
	}

	// the old queue is empty, so B in route waits and sees A
	f.find(userB, VariantRoute)
	wantWaiting(t, f.conns[userB], waitID{userA, VariantClassic})
}

func TestRacingPlayGetsInvalidState(t *testing.T) {
	// A and B both press "Play" on each other: the first find pairs them, the second is an error
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.find(userA, VariantRoute)
	f.find(userB, VariantClassic)
	f.find(userA, VariantClassic)
	f.find(userB, VariantRoute)

	wantError(t, cb, ErrCodeInvalidState)
	wantMatch(t, ca, userB, false)
}

func TestOldClientNeverSeesWaiting(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.login(userB)

	f.find(userB, "")
	f.find(userA, VariantRoute)

	if cb.count(TypeWaiting) != 0 {
		t.Fatalf("old client got waiting: %s", cb.msgs)
	}

	// the old client waits in classic and is offered to the new one
	wantWaiting(t, ca, waitID{userB, VariantClassic})
}

func TestRouteWaitsWithoutBots(t *testing.T) {
	f := newBotFixture(t, true, botIDs...)
	f.hub.cfg.Geo = routeIndex(t)

	ca := f.loginNew(userA)
	f.find(userA, VariantRoute)
	f.advance(10 * botsWait)

	if ca.count(TypeMatch) != 0 {
		t.Fatalf("a bot joined a Route player: %s", ca.msgs)
	}

	// the same player in the classic queue gets a bot
	f.find(userA, VariantClassic)
	f.advance(botsWait)
	wantType(t, ca, TypeMatch)
}

func TestBotNotListedAsWaiting(t *testing.T) {
	f := newBotFixture(t, true, botIDs...)
	f.hub.cfg.Geo = routeIndex(t)

	ca := f.loginNew(userA)
	f.find(userA, VariantRoute)

	if ca.count(TypeWaiting) != 0 {
		t.Fatalf("bots listed: %s", ca.msgs)
	}
}

func TestSwitchedPlayerDoesNotGetBotAtOldWait(t *testing.T) {
	f := newBotFixture(t, true, botIDs...)
	f.hub.cfg.Geo = routeIndex(t)

	ca := f.loginNew(userA)
	f.find(userA, VariantClassic)
	f.advance(botsWait / 2)
	f.find(userA, VariantRoute)
	f.advance(botsWait)

	if ca.count(TypeMatch) != 0 {
		t.Fatalf("stale bot wait matched a Route player: %s", ca.msgs)
	}
}

func TestRouteGameInHub(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.find(userA, VariantRoute)
	f.find(userB, VariantRoute)

	f.send(userA, ClientMsg{Type: TypeWord, Text: "москва"})
	f.send(userB, ClientMsg{Type: TypeWord, Text: "анапа"})

	m := wantType(t, ca, TypeWord)
	if m["km"] != float64(km("москва", "анапа")) {
		t.Fatalf("word: %v", m)
	}

	// 28 more moves by timeout; the 30th ends the game
	for range 2*movesPerPlayer - 2 {
		f.advance(moveTime)
	}

	m = wantType(t, cb, TypeGameOver)
	if m["reason"] != ReasonRouteCompleted || m["loser"] != float64(userA) {
		t.Fatalf("gameOver: %v", m)
	}

	if cb.count(TypeSkip) != 2*movesPerPlayer-2 {
		t.Fatalf("%d skips", cb.count(TypeSkip))
	}

	if len(f.st.games) != 1 || f.st.games[0].Variant != VariantRoute || f.st.games[0].Words != 2 {
		t.Fatalf("recorded: %+v", f.st.games)
	}

	// both are free again
	f.find(userA, VariantRoute)
	wantType(t, ca, TypeQueued)
}

func TestRouteGameEndedByWordFreesPlayers(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.find(userA, VariantRoute)
	f.find(userB, VariantRoute)

	f.send(userA, ClientMsg{Type: TypeWord, Text: "москва"})

	for range 2*movesPerPlayer - 2 {
		f.advance(moveTime)
	}

	// the 30th move is an accepted word
	f.send(userB, ClientMsg{Type: TypeWord, Text: "анапа"})
	wantType(t, cb, TypeGameOver)

	if len(f.hub.rooms) != 0 {
		t.Fatalf("%d rooms left", len(f.hub.rooms))
	}

	f.find(userA, VariantRoute)
	wantType(t, ca, TypeQueued)

	f.find(userB, VariantRoute)
	wantType(t, cb, TypeMatch)
}

func TestRouteInvite(t *testing.T) {
	f := newRouteHubFixture(t)
	f.st.befriend(userA, userB)
	ca, cb := f.loginNew(userA), f.loginNew(userB)

	f.send(userA, ClientMsg{Type: TypeInvite, UserID: userB, Variant: VariantRoute})
	wantInviteStatus(t, ca, userB, InviteSent)

	if got := f.push.calls[0].data["variant"]; got != VariantRoute {
		t.Fatalf("push: %v", f.push.calls[0].data)
	}

	f.send(userB, ClientMsg{Type: TypeInviteReply, UserID: userA, Accept: true})

	if m := wantType(t, cb, TypeMatch); m["variant"] != VariantRoute {
		t.Fatalf("match: %v", m)
	}

	wantMatch(t, ca, userB, true)
}

func TestRouteInviteAcceptedByOldClient(t *testing.T) {
	f := newRouteHubFixture(t)
	f.st.befriend(userA, userB)
	ca, cb := f.loginNew(userA), f.login(userB)

	f.send(userA, ClientMsg{Type: TypeInvite, UserID: userB, Variant: VariantRoute})
	wantInviteStatus(t, ca, userB, InviteSent)

	f.send(userB, ClientMsg{Type: TypeInviteReply, UserID: userA, Accept: true})

	wantInviteStatus(t, cb, userA, InviteExpired)
	wantInviteStatus(t, ca, userB, InviteOutdated)

	if cb.count(TypeMatch) != 0 || ca.count(TypeMatch) != 0 {
		t.Fatal("a game started")
	}

	// the inviter is free again
	f.find(userA, VariantClassic)
	wantType(t, ca, TypeQueued)
}

func TestRouteInviteNeedsFeature(t *testing.T) {
	f := newRouteHubFixture(t)
	f.st.befriend(userA, userB)
	ca := f.login(userA)

	f.send(userA, ClientMsg{Type: TypeInvite, UserID: userB, Variant: VariantRoute})
	wantError(t, ca, ErrCodeInvalidState)

	if f.push.count() != 0 {
		t.Fatal("pushed")
	}
}

func TestClassicInvitePushHasNoVariant(t *testing.T) {
	f := newRouteHubFixture(t)
	f.st.befriend(userA, userB)
	f.loginNew(userA)
	f.loginNew(userB)

	f.invite(userA, userB)

	if _, ok := f.push.calls[0].data["variant"]; ok {
		t.Fatalf("push: %v", f.push.calls[0].data)
	}
}

// An old client has no features: whatever the server offers, its classic play is what it was.
func TestOldClientClassicFlowUnchanged(t *testing.T) {
	f := newRouteHubFixture(t)
	f.st.befriend(userA, userB)

	ca, cb := f.login(userA), f.login(userB)

	// matching, as before
	f.send(userA, ClientMsg{Type: TypeFind})
	f.send(userB, ClientMsg{Type: TypeFind})

	opp := func(id int64, name string) Opponent {
		return Opponent{ID: id, Name: name, Friendship: FriendshipFriends}
	}

	if !bytes.Equal(ca.msgs[len(ca.msgs)-1], Match(1, opp(userB, "B"), true, 92)) ||
		!bytes.Equal(cb.msgs[len(cb.msgs)-1], Match(1, opp(userA, "A"), false, 92)) {
		t.Fatalf("match: %s / %s", ca.msgs[len(ca.msgs)-1], cb.msgs[len(cb.msgs)-1])
	}

	f.send(userA, ClientMsg{Type: TypeWord, Text: "москва"})

	if !bytes.Equal(cb.msgs[len(cb.msgs)-1], Word(userA, "москва", WordAccepted)) {
		t.Fatalf("word: %s", cb.msgs[len(cb.msgs)-1])
	}

	// a timeout still loses
	f.advance(moveTime)

	want := GameOver(ReasonTimeout, userB, 1, 92)
	if !bytes.Equal(ca.msgs[len(ca.msgs)-1], want) || !bytes.Equal(cb.msgs[len(cb.msgs)-1], want) {
		t.Fatalf("gameOver: %s, want %s", ca.msgs[len(ca.msgs)-1], want)
	}

	if len(f.st.games) != 1 || f.st.games[0].Variant != VariantClassic {
		t.Fatalf("history: %+v", f.st.games)
	}

	for _, c := range []*fakeConn{ca, cb} {
		for _, typ := range []string{TypeWaiting, TypeSkip} {
			if c.count(typ) != 0 {
				t.Errorf("old client got %s", typ)
			}
		}
	}
}

func TestOldClientInviteUnchanged(t *testing.T) {
	f := newRouteHubFixture(t)
	f.st.befriend(userA, userB)
	ca, cb := f.login(userA), f.login(userB)

	f.invite(userA, userB)

	if want := map[string]string{"type": "invite", "fromId": "1", "fromName": "A"}; len(f.push.calls[0].data) != len(want) {
		t.Fatalf("push: %v", f.push.calls[0].data)
	}

	f.send(userB, ClientMsg{Type: TypeInviteReply, UserID: userA, Accept: true})
	wantMatch(t, ca, userB, true)
	wantMatch(t, cb, userA, false)
}

func TestOldClientAndNewClientPlayClassic(t *testing.T) {
	f := newRouteHubFixture(t)
	ca, cb := f.loginNew(userA), f.login(userB)

	f.find(userA, VariantClassic)
	f.find(userB, "")

	if m := wantMatch(t, ca, userB, true); m["variant"] != nil {
		t.Fatalf("match: %v", m)
	}

	wantMatch(t, cb, userA, false)
}

func TestOldQueuedClientCannotSwitch(t *testing.T) {
	f := newRouteHubFixture(t)
	ca := f.login(userA)

	f.find(userA, "")
	f.find(userA, "")
	wantError(t, ca, ErrCodeInvalidState)
}
