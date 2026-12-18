// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"

	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/rt/jpa"
)

// The witness proves the complete handler, repository proxy and fetch
// graph for one configuration. No source translation is needed. A closed
// operation outside that set needs the source lane, which cannot yet be
// combined with this one in a single binary.
func (st *State) buildReads(opt *Options, out string) (*Result, error) {
	m, model := st.Manifest, st.Analysis.JPA
	if len(m.ReferenceConfigs) != 1 || m.Facts != "" || len(m.Describe) > 0 || len(m.Modules) > 0 || opt.WiringOnly {
		return nil, fmt.Errorf("JPA reads need one witnessed configuration without modules, additional facts or wiring overrides")
	}
	rc := m.ReferenceConfigs[0]
	if rc.Name != model.Profile || len(rc.Args) > 0 || len(rc.Env) > 0 || rc.Dir != "" {
		return nil, fmt.Errorf("JPA witness covers profile %q only, without configuration overrides", model.Profile)
	}
	later := map[string]*LaterBlocker{}
	st.replan(opt.Version, nil)
	var reads []jpa.Read
	var writes []jpa.Write
	for _, res := range st.Plan.Converted() {
		op := res.Operation
		if op.HTTPMethod != "GET" {
			// A witnessed write (🎯T29.4), keyed by method and path.
			wr, ok := model.Writes[op.HTTPMethod+" "+op.Path]
			if !ok || wr.Controller != op.Class || wr.Handler != op.Method {
				later[op.Name] = &LaterBlocker{Stage: "JPA", What: "cannot combine witnessed writes and source translation", Count: 1}
				continue
			}
			writes = append(writes, wr)
			continue
		}
		r, ok := model.Reads[op.Path]
		if !ok || op.HTTPMethod != "GET" || r.Controller != op.Class || r.Handler != op.Method {
			later[op.Name] = &LaterBlocker{Stage: "JPA", What: "cannot combine witnessed reads and source translation", Count: 1}
			continue
		}
		reads = append(reads, r)
	}
	if len(later) > 0 {
		st.replan(opt.Version, later)
	}
	result := &Result{State: st, Identity: st.identity}
	if len(st.Plan.Questions) > 0 {
		return result, &QuestionsError{Questions: st.Plan.Questions}
	}
	if len(reads)+len(writes) == 0 {
		return result, fmt.Errorf("no closed JPA reads or writes selected")
	}
	output := gen.NewOutput()
	if err := gen.EmitJPA(output, m.GoModule, model.Digest, st.identity, reads, writes); err != nil {
		return nil, err
	}
	region := fmt.Sprintf("# %s\n\nOnly profile %s is supported. The JPA witness digest is %s.\n\nThe program reads HTTP_ADDR, JDBC_URL, DB_USER and DB_PASSWORD. Set JAGO_UPSTREAM_URL for operations kept on Java.\n", m.Name, model.Profile, model.Digest)
	if err := output.Add("REGION.md", []byte(region)); err != nil {
		return nil, err
	}
	result.Output, result.Digest, result.Dir = output, output.Digest(), out
	return checkOutput(result, opt)
}
