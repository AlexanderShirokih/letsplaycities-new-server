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

	for _, s := range queued {
		if !s.route {
			continue
		}

		players, err := h.waitingFor(s, queued)
		if err != nil {
			log.Printf("game: waiting list for user %d: %v", s.user.ID, err)

			continue
		}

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

// waitingFor lists the queued players of other variants that s is not blocked with. Bots never
// queue, so they are not listed.
func (h *Hub) waitingFor(s *session, queued []*session) ([]WaitingPlayer, error) {
	var players []WaitingPlayer

	for _, q := range queued {
		if q.variant == s.variant {
			continue
		}

		rel, err := h.relation(s.user.ID, q.user.ID)
		if err != nil {
			return nil, err
		}

		if rel.Blocked != store.BlockedNone {
			continue
		}

		players = append(players, WaitingPlayer{
			ID: q.user.ID, Name: q.user.Name, AvatarHash: optional(q.user.AvatarHash), Variant: q.variant,
		})
	}

	return players, nil
}
