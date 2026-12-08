package game

import (
	"log"
	"slices"

	"lps/internal/store"
)

// waitID identifies an entry of a waiting list, to tell whether the list changed.
type waitID struct {
	id      int64
	variant string
}

// syncWaiting sends every waiting Route-capable player the people who wait in other variants,
// if the list changed since the last one sent. It runs after the events that changed a queue.
func (h *Hub) syncWaiting() {
	if !h.waitDirty {
		return
	}

	h.waitDirty = false

	queued := h.allQueued()

	// Only Route-capable players get waiting lists; without them, skip the database.
	if !slices.ContainsFunc(queued, func(s *session) bool { return s.route }) {
		return
	}

	blocked, err := h.blockedAmong(queued)
	if err != nil {
		log.Printf("game: waiting lists: %v", err)

		return
	}

	for _, s := range queued {
		if !s.route {
			continue
		}

		players := waitingFor(s, queued, blocked)

		ids := make([]waitID, len(players))
		for i, p := range players {
			ids[i] = waitID{p.ID, p.Variant}
		}

		if slices.Equal(ids, s.waitSent) || (len(ids) == 0 && len(s.waitSent) == 0) {
			continue
		}

		s.waitSent = ids
		s.Send(Waiting(players))
	}
}

// allQueued returns the queued sessions of all variants in the order of joining.
func (h *Hub) allQueued() []*session {
	var all []*session

	for _, q := range h.queues {
		all = append(all, q...)
	}

	slices.SortFunc(all, func(a, b *session) int { return int(a.queuedAt - b.queuedAt) })

	return all
}

// blockedAmong fetches, in one query, the pairs of the sessions that block each other either way.
func (h *Hub) blockedAmong(queued []*session) (map[[2]int64]struct{}, error) {
	ids := make([]int64, len(queued))
	for i, q := range queued {
		ids[i] = q.user.ID
	}

	ctx, cancel := h.callCtx()
	defer cancel()

	return h.st.BlockedAmong(ctx, ids)
}

// waitingFor lists the queued players of other variants that s is not blocked with. Bots never
// queue, so they are not listed.
func waitingFor(s *session, queued []*session, blocked map[[2]int64]struct{}) []WaitingPlayer {
	var players []WaitingPlayer

	for _, q := range queued {
		if q.variant == s.variant {
			continue
		}

		if _, ok := blocked[store.BlockKey(s.user.ID, q.user.ID)]; ok {
			continue
		}

		players = append(players, WaitingPlayer{
			ID: q.user.ID, Name: q.user.Name, AvatarHash: optional(q.user.AvatarHash), Variant: q.variant,
		})
	}

	return players
}
