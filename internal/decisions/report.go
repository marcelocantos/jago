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
	// Suite names the suite the replay ran.
	Suite       string `json:"suite"`
	Result      string `json:"result"`
	PassedCount int    `json:"passed"`
	Failed      int    `json:"failed"`
	Errors      int    `json:"errors"`
	// Candidate names the stand the report judged. CandidateIdentity is
	// the build identity of the candidate, when the oracle records it.
	Candidate         string       `json:"candidate"`
	CandidateIdentity string       `json:"candidate_identity"`
	Cases             []ReportCase `json:"cases"`
	// Measurement is set in a report of the original application run
	// with a participant left out (Decision.Measurement).
	Measurement *ReportMeasurement `json:"measurement"`
}

// ReportMeasurement says which participant a replay left out and the
// beans it removed.
type ReportMeasurement struct {
	Participant string   `json:"participant"`
	Omitted     []string `json:"omitted"`
	// JarSHA256 is the application jar the replay ran.
	JarSHA256 string `json:"jar_sha256"`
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
	for _, c := range r.Cases {
		if c.Result != "pass" || c.Error != "" || len(c.Differences) > 0 {
			continue
		}
		if requestServedBy(c.Operation, op, contextPaths) {
			return true
		}
	}
	return false
}

// requestServedBy reports whether a request ("POST /petclinic/api/owners/7?x=1",
// the path as the client sent it) is one the operation op ("POST
// /api/owners/{ownerId}") serves, under one of the context paths.
func requestServedBy(request, op string, contextPaths []string) bool {
	method, path, ok := strings.Cut(op, " ")
	if !ok {
		return false
	}
	ctxs := append([]string{""}, contextPaths...)
	cm, cp, ok := strings.Cut(strings.TrimSpace(request), " ")
	// The method "*" is a handler that answers every method.
	if !ok || (method != "*" && !strings.EqualFold(cm, method)) {
		return false
	}
	cp, _, _ = strings.Cut(cp, "?")
	for _, ctx := range ctxs {
		ctx = strings.TrimSuffix(ctx, "/")
		if rest, ok := strings.CutPrefix(cp, ctx); ok && pathMatches(path, rest) {
			return true
		}
	}
	return false
}

// measurementProblem says why a report of the original application run
// without a participant does not show the converted operations the
// same, or returns "". Every case passed, except that a difference may
// lie in a request that no converted operation serves: the hybrid
// answers those from the Java service, with the participant present.
// The measurement records the request each difference was found at
// ("request", read from the reference recording by the step); a
// difference without one counts against it.
func (r *Report) measurementProblem(converted, contextPaths []string) string {
	if r.Errors != 0 || len(r.Cases) == 0 {
		return "records differences or errors"
	}
	for _, c := range r.Cases {
		if c.CandidateIdentity != r.CandidateIdentity {
			return fmt.Sprintf("records build identity for case %q as %q, expected %q", c.Case, c.CandidateIdentity, r.CandidateIdentity)
		}
		if c.Error != "" || (c.Result != "pass" && len(c.Differences) == 0) {
			return fmt.Sprintf("records an error in case %q", c.Case)
		}
		for _, raw := range c.Differences {
			var d struct {
				Request string `json:"request"`
			}
			if json.Unmarshal(raw, &d) != nil || d.Request == "" {
				return fmt.Sprintf("records a difference in case %q that is not tied to a request", c.Case)
			}
			for _, op := range converted {
				if requestServedBy(d.Request, op, contextPaths) {
					return fmt.Sprintf("records a difference in case %q at %s, which converted operation %s serves", c.Case, d.Request, op)
				}
			}
		}
	}
	return ""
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
