// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"fmt"
	"sort"
	"strings"
)

// Report is the census of the corpus outside the held-out split.
type Report struct {
	Services []*Service `json:"services"`
	// NotMeasured names services that could not be measured, with the
	// reason. They are part of the denominator.
	NotMeasured map[string]string `json:"not_measured"`
	HeldOut     []string          `json:"held_out_not_read"`

	Totals       Totals       `json:"totals"`
	SeamTypes    []Ranked     `json:"framework_types_by_services"`
	SeamMembers  []Ranked     `json:"framework_members_by_services"`
	Injected     []Ranked     `json:"injected_framework_types_by_services"`
	Stereotypes  []Ranked     `json:"stereotypes_by_services"`
	Extensions   []Ranked     `json:"extension_types_by_services"`
	FirstBlocker []Ranked     `json:"first_blockers_by_operations"`
	Curve        []CurvePoint `json:"closure_curve"`
	// Environments compares each service's reference configurations in
	// pairs (environments.go): the second half of T7's third criterion.
	Environments EnvironmentReport `json:"environments"`
	Verdict      Verdict           `json:"verdict"`
}

// Totals are corpus-wide counts.
type Totals struct {
	Services             int `json:"services_measured"`
	Operations           int `json:"operations"`
	WriteOperations      int `json:"write_operations"`
	OperationsClosing    int `json:"operations_closing"`
	WriteOperationsClose int `json:"write_operations_closing"`
	OpenSites            int `json:"open_sites"`
	DistinctSeamTypes    int `json:"distinct_framework_types"`
	DistinctSeamMembers  int `json:"distinct_framework_members"`
	DistinctBlockers     int `json:"distinct_blockers"`
}

// Ranked is one item with the services (or operations) that use it.
type Ranked struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// CurvePoint answers: if the N most widely used blockers were
// supported, how many operations would close?
type CurvePoint struct {
	Modelled        int `json:"blockers_supported"`
	Closing         int `json:"operations_closing"`
	WriteClosing    int `json:"write_operations_closing"`
	ServicesClosing int `json:"services_fully_closing"`
}

// Verdict states what the distribution says about the lane ladder.
type Verdict struct {
	// DenseHead: a small share of blockers accounts for most uses.
	DenseHead bool `json:"dense_head"`
	// HeadSize is how many blockers cover half of all blocker uses.
	HeadSize int `json:"blockers_covering_half_of_uses"`
	// ForHalfOfWrites is how many of the most widely used blockers
	// must be supported before half of the write operations close; 0
	// when no number of them reaches half.
	ForHalfOfWrites int `json:"blockers_needed_for_half_of_writes"`
	// ForHalfOfOps is the same for all operations.
	ForHalfOfOps int `json:"blockers_needed_for_half_of_operations"`
	// CommonBlockers is how many blockers at least a third of the
	// services (and at least two) use; WritesClosingWithCommon is how
	// many write operations close once exactly those are supported.
	CommonBlockers          int `json:"common_blockers"`
	WritesClosingWithCommon int `json:"write_operations_closing_with_common_supported"`
	OpsClosingWithCommon    int `json:"operations_closing_with_common_supported"`
	// LadderFails is the kill criterion, fixed before the corpus was
	// measured (docs/judgement-calls.md J15): with every common
	// blocker supported, fewer than one write operation in ten closes.
	LadderFails bool `json:"lane_ladder_fails_as_headline"`
	// The same count with only the blockers in each handler's own
	// call tree, ignoring the code Spring applies around every
	// request. Not the criterion: the closure counts startup-time
	// consumers as cross-cutting, so the criterion's count is an
	// upper bound on what blocks an operation and this is a lower
	// bound. Reported so the verdict's sensitivity can be read.
	WritesClosingOwnOnly int `json:"write_operations_closing_with_common_supported_own_call_tree_only"`
	OpsClosingOwnOnly    int `json:"operations_closing_with_common_supported_own_call_tree_only"`
	// EnvironmentsStatement is the one sentence on how often two
	// environments of one service need different code. It is not part of
	// the pre-registered criterion or of Statement.
	EnvironmentsStatement string `json:"environments_statement"`
	Statement             string `json:"statement"`
}

func rank(counts map[string]int) []Ranked {
	out := make([]Ranked, 0, len(counts))
	for k, v := range counts {
		out = append(out, Ranked{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Aggregate computes the corpus-wide part of the report.
func Aggregate(r *Report) {
	types, members, injected, stereo, ext, first := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	blockerServices := map[string]map[string]bool{}
	blockerUses := map[string]int{}
	t := &r.Totals
	*t = Totals{}
	for _, s := range r.Services {
		t.Services++
		t.OpenSites += s.Sites.OpenSites
		for _, x := range s.SeamTypes {
			types[x]++
		}
		for _, x := range s.SeamMembers {
			members[x]++
		}
		for _, x := range s.InjectedFrameworkTypes {
			injected[x]++
		}
		for x := range s.Stereotypes {
			stereo[x]++
		}
		for _, x := range s.ExtensionTypes {
			ext[x]++
		}
		for _, op := range s.Operations {
			t.Operations++
			if op.Write {
				t.WriteOperations++
			}
			if op.Closes {
				t.OperationsClosing++
				if op.Write {
					t.WriteOperationsClose++
				}
			}
			if op.First != nil {
				first[op.First.Kind+" "+op.First.Name]++
			}
			for _, b := range op.Blockers {
				blockerUses[b]++
				if blockerServices[b] == nil {
					blockerServices[b] = map[string]bool{}
				}
				blockerServices[b][s.Name] = true
			}
		}
	}
	t.DistinctSeamTypes, t.DistinctSeamMembers, t.DistinctBlockers = len(types), len(members), len(blockerUses)
	r.SeamTypes, r.SeamMembers, r.Injected, r.Stereotypes, r.Extensions, r.FirstBlocker = rank(types), rank(members), rank(injected), rank(stereo), rank(ext), rank(first)

	// Order blockers by how many services use them, then by uses: the
	// order a pack author would take them in.
	order := make([]string, 0, len(blockerUses))
	for b := range blockerUses {
		order = append(order, b)
	}
	sort.Slice(order, func(i, j int) bool {
		si, sj := len(blockerServices[order[i]]), len(blockerServices[order[j]])
		if si != sj {
			return si > sj
		}
		if blockerUses[order[i]] != blockerUses[order[j]] {
			return blockerUses[order[i]] > blockerUses[order[j]]
		}
		return order[i] < order[j]
	})
	position := map[string]int{}
	for i, b := range order {
		position[b] = i + 1
	}
	// An operation closes once its worst-placed blocker is supported.
	type need struct {
		n     int
		write bool
		svc   string
	}
	var needs []need
	svcNeed := map[string]int{}
	for _, s := range r.Services {
		if _, ok := svcNeed[s.Name]; !ok {
			svcNeed[s.Name] = 0
		}
		for _, op := range s.Operations {
			n := 0
			for _, b := range op.Blockers {
				if position[b] > n {
					n = position[b]
				}
			}
			needs = append(needs, need{n, op.Write, s.Name})
			if n > svcNeed[s.Name] {
				svcNeed[s.Name] = n
			}
		}
	}
	point := func(n int) CurvePoint {
		p := CurvePoint{Modelled: n}
		for _, nd := range needs {
			if nd.n <= n {
				p.Closing++
				if nd.write {
					p.WriteClosing++
				}
			}
		}
		for name, sn := range svcNeed {
			has := false
			for _, s := range r.Services {
				has = has || (s.Name == name && len(s.Operations) > 0)
			}
			if has && sn <= n {
				p.ServicesClosing++
			}
		}
		return p
	}
	r.Curve = nil
	for _, n := range []int{0, 10, 25, 50, 100, 150, 200, 300, 400, 600, 800, 1200, 1600, 2400} {
		if n > len(order) {
			break
		}
		r.Curve = append(r.Curve, point(n))
	}
	r.Curve = append(r.Curve, point(len(order)))

	v := &r.Verdict
	*v = Verdict{}
	totalUses := 0
	for _, u := range blockerUses {
		totalUses += u
	}
	byUses := append([]string{}, order...)
	sort.Slice(byUses, func(i, j int) bool { return blockerUses[byUses[i]] > blockerUses[byUses[j]] })
	acc := 0
	for i, b := range byUses {
		acc += blockerUses[b]
		if acc*2 >= totalUses {
			v.HeadSize = i + 1
			break
		}
	}
	v.DenseHead = len(order) > 0 && v.HeadSize*10 <= len(order)
	for n := 0; n <= len(order); n++ {
		p := point(n)
		if v.ForHalfOfOps == 0 && t.Operations > 0 && p.Closing*2 >= t.Operations {
			v.ForHalfOfOps = n
		}
		if v.ForHalfOfWrites == 0 && t.WriteOperations > 0 && p.WriteClosing*2 >= t.WriteOperations {
			v.ForHalfOfWrites = n
		}
		if v.ForHalfOfOps > 0 && v.ForHalfOfWrites > 0 {
			break
		}
	}
	// The kill criterion (J15): support every blocker that at least a
	// third of the services use, and see how many writes close. The
	// common blockers are a prefix of the order, which sorts by
	// service count first.
	threshold := (t.Services + 2) / 3
	if threshold < 2 {
		threshold = 2
	}
	for _, b := range order {
		if len(blockerServices[b]) >= threshold {
			v.CommonBlockers++
		}
	}
	pc := point(v.CommonBlockers)
	v.WritesClosingWithCommon, v.OpsClosingWithCommon = pc.WriteClosing, pc.Closing
	v.LadderFails = t.WriteOperations > 0 && v.WritesClosingWithCommon*10 < t.WriteOperations
	for _, s := range r.Services {
		for _, op := range s.Operations {
			closes := true
			for _, b := range op.OwnBlockers {
				closes = closes && position[b] <= v.CommonBlockers
			}
			if closes {
				v.OpsClosingOwnOnly++
				if op.Write {
					v.WritesClosingOwnOnly++
				}
			}
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d services measured, %d operations (%d writes), %d distinct blockers. ", t.Services, t.Operations, t.WriteOperations, len(order))
	fmt.Fprintf(&sb, "Today %d operations close (%d writes). ", t.OperationsClosing, t.WriteOperationsClose)
	if v.DenseHead {
		fmt.Fprintf(&sb, "The distribution has a dense head: %d of %d blockers account for half of all uses. ", v.HeadSize, len(order))
	} else {
		fmt.Fprintf(&sb, "The distribution does not have a dense head: it takes %d of %d blockers to account for half of all uses. ", v.HeadSize, len(order))
	}
	fmt.Fprintf(&sb, "%d blockers are common (used by at least %d of the %d services). With all of them supported, %d of %d operations and %d of %d write operations close. ", v.CommonBlockers, threshold, t.Services, v.OpsClosingWithCommon, t.Operations, v.WritesClosingWithCommon, t.WriteOperations)
	fmt.Fprintf(&sb, "Half of all operations close once the %d most widely used blockers are supported; half of the write operations once %d are. ", v.ForHalfOfOps, v.ForHalfOfWrites)
	if v.LadderFails {
		sb.WriteString("Supporting every individually common blocker fails the write-closure test fixed before the census (fewer than one write in ten closing): it leaves more than nine write operations in ten on Java. Target T7 records that outcome as a failure of the lane ladder as the headline strategy; what the test does and does not decide is in the limits below.")
	} else {
		sb.WriteString("By the criterion fixed before the census (fewer than one write in ten closing with every common blocker supported), the lane ladder is not refuted.")
	}
	fmt.Fprintf(&sb, " For information, and not the criterion: counting only the blockers in each handler's own call tree, and none of the code Spring applies around every request, %d of %d operations and %d of %d write operations would close with the common blockers supported.", v.OpsClosingOwnOnly, t.Operations, v.WritesClosingOwnOnly, t.WriteOperations)
	v.Statement = sb.String()
	aggregateEnvironments(r)
}
