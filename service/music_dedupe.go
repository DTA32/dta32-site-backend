package service

import (
	"sort"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
)

// DedupePass is one matching round. Earlier passes are stricter and claim pairs first.
type DedupePass struct {
	Name          string
	Window        time.Duration
	RequireArtist bool
}

// DefaultPasses was tuned on the 2026-12 exports: 96% of real Last.fm↔Spotify pairs start
// within 30 s of each other once Spotify's end-of-play ts is shifted back by ms_played.
var DefaultPasses = []DedupePass{
	{Name: "A: title + artist, ±120s", Window: 120 * time.Second, RequireArtist: true},
	{Name: "B: title + artist, ±600s", Window: 600 * time.Second, RequireArtist: true},
	{Name: "C: title only, ±30s", Window: 30 * time.Second, RequireArtist: false},
}

// Pair is one accepted match between two rows from different sources.
type Pair struct {
	A, B  int64
	Delta time.Duration
	Pass  int
}

type DedupeResult struct {
	Pairs []Pair
	Marks []model.DedupeMark
}

// Dedupe links plays of the same track from different sources that started close together.
// Each row gets at most one partner per other source (one Spotify play cannot absorb two
// Last.fm scrobbles), pairs are accepted nearest-first, and linked rows collapse into one
// winner chosen by source precedence (then earliest id). Same-source rows are never merged:
// playing a song twice in a row is two plays.
func Dedupe(rows []model.DedupeRow, passes []DedupePass) DedupeResult {
	byID := make(map[int64]*model.DedupeRow, len(rows))
	groups := map[string][]*model.DedupeRow{}
	for i := range rows {
		r := &rows[i]
		r.ArtistSet = helper.ArtistSet(r.Artist)
		byID[r.ID] = r
		groups[r.TitleKey] = append(groups[r.TitleKey], r)
	}
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool { return g[i].PlayedAt.Before(g[j].PlayedAt) })
	}

	// partner[id][source] = matched row id from that source
	partner := map[int64]map[model.Source]int64{}
	free := func(id int64, src model.Source) bool {
		_, taken := partner[id][src]
		return !taken
	}
	link := func(a, b *model.DedupeRow) {
		if partner[a.ID] == nil {
			partner[a.ID] = map[model.Source]int64{}
		}
		if partner[b.ID] == nil {
			partner[b.ID] = map[model.Source]int64{}
		}
		partner[a.ID][b.Source] = b.ID
		partner[b.ID][a.Source] = a.ID
	}

	var res DedupeResult
	for pi, pass := range passes {
		var cands []Pair
		for _, g := range groups {
			for i, a := range g {
				for j := i + 1; j < len(g); j++ {
					b := g[j]
					d := b.PlayedAt.Sub(a.PlayedAt)
					if d > pass.Window {
						break
					}
					if a.Source == b.Source {
						continue
					}
					if pass.RequireArtist && !helper.ArtistsOverlap(a.ArtistSet, b.ArtistSet) {
						continue
					}
					cands = append(cands, Pair{A: a.ID, B: b.ID, Delta: d, Pass: pi})
				}
			}
		}
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].Delta != cands[j].Delta {
				return cands[i].Delta < cands[j].Delta
			}
			if cands[i].A != cands[j].A {
				return cands[i].A < cands[j].A
			}
			return cands[i].B < cands[j].B
		})
		for _, c := range cands {
			a, b := byID[c.A], byID[c.B]
			if free(a.ID, b.Source) && free(b.ID, a.Source) {
				link(a, b)
				res.Pairs = append(res.Pairs, c)
			}
		}
	}

	// Collapse linked components (e.g. lastfm↔spotify and lastfm↔apple_music) into one winner.
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(partner))
	for id := range partner {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, start := range ids {
		if seen[start] {
			continue
		}
		var comp []*model.DedupeRow
		stack := []int64{start}
		seen[start] = true
		for len(stack) > 0 {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, byID[id])
			for _, p := range partner[id] {
				if !seen[p] {
					seen[p] = true
					stack = append(stack, p)
				}
			}
		}
		sort.Slice(comp, func(i, j int) bool {
			pi, pj := comp[i].Source.Precedence(), comp[j].Source.Precedence()
			if pi != pj {
				return pi < pj
			}
			return comp[i].ID < comp[j].ID
		})
		for _, r := range comp[1:] {
			res.Marks = append(res.Marks, model.DedupeMark{Loser: r.ID, Winner: comp[0].ID})
		}
	}
	sort.Slice(res.Marks, func(i, j int) bool { return res.Marks[i].Loser < res.Marks[j].Loser })
	return res
}
