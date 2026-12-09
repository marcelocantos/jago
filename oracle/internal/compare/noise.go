// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package compare derives noise from control runs and compares a
// candidate's recording with the reference.
package compare

import (
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

type position struct {
	channel string
	path    string
	token   int
}

// DeriveNoise finds what differs between the reference and control runs
// of the same stand. Positions whose values move together across runs
// (one generated id seen in a response, a later request, a bind value and
// a row) become one correlated group; the rest are masked. Where the
// structure itself differs the subtree is marked unstable.
func DeriveNoise(ref *model.Case, controls []*model.Case, o project.Options) *model.CaseNoise {
	rv := project.Project(ref, o)
	views := []project.Views{rv}
	for _, c := range controls {
		views = append(views, project.Project(c, o))
	}
	noisy := map[position]bool{}
	unstable := map[string]map[string]bool{} // channel → paths
	markUnstable := func(ch string, path []string) {
		if unstable[ch] == nil {
			unstable[ch] = map[string]bool{}
		}
		unstable[ch][project.PathString(path)] = true
	}
	for _, cv := range views[1:] {
		for _, ch := range model.Channels {
			project.Walk(nil, toAny(rv[ch]), toAny(cv[ch]), func(path []string, a, b any, p project.Presence, shape bool) {
				if p != project.Both || shape {
					parent := path
					if p != project.Both && len(path) > 0 {
						parent = path[:len(path)-1]
					}
					markUnstable(ch, parent)
					return
				}
				if project.LeafEqual(a, b) {
					return
				}
				as, aok := project.LeafString(a)
				bs, bok := project.LeafString(b)
				ps := project.PathString(path)
				if !aok || !bok {
					noisy[position{ch, ps, -1}] = true
					return
				}
				at, bt := project.Tokenize(as), project.Tokenize(bs)
				if len(at) != len(bt) {
					noisy[position{ch, ps, -1}] = true
					return
				}
				for i := range at {
					if at[i].Text != bt[i].Text {
						noisy[position{ch, ps, i}] = true
					}
				}
			})
		}
	}
	// A whole-leaf entry supersedes token entries at the same path.
	for pos := range noisy {
		if pos.token >= 0 && noisy[position{pos.channel, pos.path, -1}] {
			delete(noisy, pos)
		}
	}
	positions := make([]position, 0, len(noisy))
	for pos := range noisy {
		if isUnstable(unstable[pos.channel], pos.path) {
			continue
		}
		positions = append(positions, pos)
	}
	sortPositions(positions)

	// Group positions by the tuple of their values across all runs.
	tuples := map[position]string{}
	samples := map[position]string{}
	for _, pos := range positions {
		var vals []string
		ok := true
		for _, v := range views {
			s, found := valueAt(v[pos.channel], pos.path, pos.token)
			if !found {
				ok = false
				break
			}
			vals = append(vals, s)
		}
		if !ok {
			continue
		}
		tuples[pos] = strings.Join(vals, "\x00")
		samples[pos] = vals[0]
	}
	members := map[string][]position{}
	for _, pos := range positions {
		if t, ok := tuples[pos]; ok {
			members[t] = append(members[t], pos)
		}
	}
	out := &model.CaseNoise{Entries: []model.NoiseEntry{}}
	groupOf := map[string]int{}
	next := 0
	for _, pos := range positions {
		e := model.NoiseEntry{Channel: pos.channel, Path: pos.path, Token: pos.token, Kind: model.NoiseMask, Sample: samples[pos]}
		if t, ok := tuples[pos]; ok && len(members[t]) > 1 {
			g, seen := groupOf[t]
			if !seen {
				next++
				g = next
				groupOf[t] = g
			}
			e.Kind = model.NoiseCorrelate
			e.Group = g
		}
		out.Entries = append(out.Entries, e)
	}
	for _, ch := range model.Channels {
		for _, p := range model.SortedKeys(unstable[ch]) {
			// Keep only the outermost unstable paths.
			if isUnstable(without(unstable[ch], p), p) {
				continue
			}
			out.Entries = append(out.Entries, model.NoiseEntry{Channel: ch, Path: p, Token: -1, Kind: model.NoiseUnstable})
		}
	}
	return out
}

func without(m map[string]bool, k string) map[string]bool {
	out := map[string]bool{}
	for x := range m {
		if x != k {
			out[x] = true
		}
	}
	return out
}

func isUnstable(paths map[string]bool, p string) bool {
	for u := range paths {
		if project.Under(p, u) {
			return true
		}
	}
	return false
}

func channelOrder(ch string) int {
	for i, c := range model.Channels {
		if c == ch {
			return i
		}
	}
	return len(model.Channels)
}

func sortPositions(ps []position) {
	sort.Slice(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.channel != b.channel {
			return channelOrder(a.channel) < channelOrder(b.channel)
		}
		if a.path != b.path {
			return pathLess(a.path, b.path)
		}
		return a.token < b.token
	})
}

// pathLess orders paths segment by segment, numbers numerically.
func pathLess(a, b string) bool {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		ai, aerr := strconv.Atoi(as[i])
		bi, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			return ai < bi
		}
		return as[i] < bs[i]
	}
	return len(as) < len(bs)
}

func toAny(items []any) any { return items }

// valueAt extracts the leaf (or one token of it) at a path.
func valueAt(items []any, path string, token int) (string, bool) {
	var cur any = items
	if path != "" {
		for _, seg := range strings.Split(path[1:], "/") {
			seg = strings.NewReplacer("~1", "/", "~0", "~").Replace(seg)
			switch t := cur.(type) {
			case map[string]any:
				v, ok := t[seg]
				if !ok {
					return "", false
				}
				cur = v
			case []any:
				i, err := strconv.Atoi(seg)
				if err != nil || i < 0 || i >= len(t) {
					return "", false
				}
				cur = t[i]
			default:
				return "", false
			}
		}
	}
	s, ok := project.LeafString(cur)
	if !ok {
		if cur == nil {
			s, ok = "null", true
		} else if b, isBool := cur.(bool); isBool {
			s, ok = strconv.FormatBool(b), true
		}
	}
	if !ok {
		return "", false
	}
	if token < 0 {
		return project.NormalizeLeaf(s), true
	}
	toks := project.Tokenize(s)
	if token >= len(toks) {
		return "", false
	}
	return project.NormalizeToken(toks[token]), true
}
