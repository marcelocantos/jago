// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package decisions

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Report is what this package reads of a report written by
// `jago-oracle replay`. The oracle is a separate program that this
// package does not import; only the fields that say what was judged
// and whether it passed are read, and anything missing, unreadable or
// unexpected counts against the report.
type Report struct {
	Result      string `json:"result"`
	PassedCount int    `json:"passed"`
	Failed      int    `json:"failed"`
	Errors      int    `json:"errors"
	"fmt"`
	// Candidate names the stand the report judged. CandidateIdentity is
	// the build identity of the candidate, when the oracle records it.
	Candidate         string       `json:"candidate"`
	CandidateIdentity string       `json:"candidate_identity"`
	Cases             []ReportCase `json:"cases"`
}

// ReportCase is one case of a report.
type ReportCase struct {
	Case string `json:"case"`
	// Operation is the request the case made, as "METHOD /path", the
	// path as the client sent it (with the servlet context path).
	Operation         string            `json:"operation"`
	CandidateIdentity string            `json:"candidate_identity"`
	Result            string            `json:"result"`
	Error             string            `json:"error"`
	Differences       []json.RawMessage `json:"differences"`
}

// ReadReport decodes a report.
func ReadReport(data []byte) (*Report, error) {
	rep := &Report{}
	if err := json.Unmarshal(data, rep); err != nil {
		return nil, errors.New("not a jago-oracle report: " + err.Error())
	}
	return rep, nil
}

// Passed reports whether the report records a run in which every case
// passed.
func (r *Report) Passed() bool {
	return r.passProblem() == ""
}

func (r *Report) passProblem() string {
	if r.Result != "pass" || r.Failed != 0 || r.Errors != 0 || len(r.Cases) == 0 || r.PassedCount != len(r.Cases) {
		return "records differences or errors"
	}
	for _, c := range r.Cases {
		if c.Result != "pass" || c.Error != "" || len(c.Differences) > 0 {
			return "records differences or errors"
		}
		if c.CandidateIdentity != r.CandidateIdentity {
			return fmt.Sprintf("records build identity for case %q as %q, expected %q", c.Case, c.CandidateIdentity, r.CandidateIdentity)
		}
	}
	return ""
}

// Covers reports whether a passed case exercised an operation. op is
// jago's name for it ("POST /api/owners/{ownerId}"); a case names the
// request ("POST /petclinic/api/owners/7" or the template), under one
// of the context paths.
func (r *Report) Covers(op string, contextPaths []string) bool {
	method, path, ok := strings.Cut(op, " ")
	if !ok {
		return false
	}
	ctxs := append([]string{""}, contextPaths...)
	for _, c := range r.Cases {
		if c.Result != "pass" || c.Error != "" || len(c.Differences) > 0 {
			continue
		}
		cm, cp, ok := strings.Cut(strings.TrimSpace(c.Operation), " ")
		if !ok || !strings.EqualFold(cm, method) {
			continue
		}
		cp, _, _ = strings.Cut(cp, "?")
		for _, ctx := range ctxs {
			ctx = strings.TrimSuffix(ctx, "/")
			if rest, ok := strings.CutPrefix(cp, ctx); ok && pathMatches(path, rest) {
				return true
			}
		}
	}
	return false
}

// pathMatches matches a request path or template against an operation's
// template: segments in braces match any one non-empty segment, and a
// trailing slash is a segment of its own, as Spring 6 and 7 route it
// (and as the oracle's coverage matcher reads it, oracle D27): a case
// sending POST /api/owners/ does not cover POST /api/owners.
func pathMatches(template, path string) bool {
	ts := strings.Split(strings.TrimPrefix(template, "/"), "/")
	ps := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(ts) != len(ps) {
		return false
	}
	for i := range ts {
		if strings.HasPrefix(ts[i], "{") && strings.HasSuffix(ts[i], "}") && ps[i] != "" {
			continue
		}
		if ts[i] != ps[i] {
			return false
		}
	}
	return true
}

// ReportPassed reads a report and says whether every case passed.
func ReportPassed(data []byte) bool {
	rep, err := ReadReport(data)
	return err == nil && rep.Passed()
}
