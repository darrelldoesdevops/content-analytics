package raw

import "github.com/darrelldoesdevops/content-analytics/internal/content"

func historyBatches(sheets []SheetPost, registrations [][]PieceLabels) map[string]bool {
	history := map[string]bool{}
	for _, s := range sheets {
		history[s.Batch] = true
	}
	for _, s := range sheets {
		if s.Planned != nil {
			delete(history, s.Batch)
		}
	}
	for _, pieces := range registrations {
		for _, p := range pieces {
			delete(history, p.Batch)
		}
	}
	return history
}

func takeOver(posts []content.Post, reads []Read, history map[string]bool) ([]content.Post, map[content.PostID]content.PostID) {
	key := func(p content.Post) string { return string(p.Platform) + " " + LinkKey(p.URL) }
	holders := map[string][]int{}
	for i, p := range posts {
		if p.URL != "" && !history[p.Batch] {
			holders[key(p)] = append(holders[key(p)], i)
		}
	}
	moved := map[content.PostID]content.PostID{}
	for _, h := range posts {
		to := holders[key(h)]
		if !history[h.Batch] || len(to) != 1 {
			continue
		}
		taker := &posts[to[0]]
		if taker.Published == nil {
			taker.Published = h.Published
		}
		moved[h.ID] = taker.ID
	}
	kept := posts[:0]
	for _, p := range posts {
		if _, ok := moved[p.ID]; !ok {
			kept = append(kept, p)
		}
	}
	for i := range reads {
		if to, ok := moved[reads[i].Post]; ok {
			reads[i].Post = to
		}
	}
	return kept, moved
}
