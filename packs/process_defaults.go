// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package packs

import (
	"regexp"
	"sort"
	"strings"
)

// process_defaults.txt lists the runtime's exported functions and
// methods that read a process default: those that reach
// rt/java.ProcessDefault through static calls, each with what it reads.
// It is derived from the runtime's source and checked current by
// TestProcessDefaultsAreCurrent (JAGO_UPDATE=1 rewrites it).
//
// LoadModel marks every model member whose Go reaches one of them
// `workflow: forbidden`, with what it reads: the marks are derived from
// the source, so a member that comes to read a default is refused in
// workflow code without anyone remembering to mark it. Calls that
// dispatch dynamically (an interface method, java.ToString of an
// Object) are not followed; the runtime mark itself fails them on a
// workflow thread.

// WorkflowFrameworks are the framework families Temporal workflow code
// may reach: Temporal's own (each member as modelled), logging (a plain
// logger logs again on replay on the JVM too) and the pure value
// libraries. Every other family is I/O or a Spring bean's state. The
// closure's workflow profile refuses the rest; TestWorkflowReachableCode
// ReadsNoHost holds what these and the JDK reach in the runtime.
var WorkflowFrameworks = map[string]bool{"temporal": true, "logging": true, "jackson": true, "lombok": true}

// processDefaults returns the list: function key to what it reads.
func processDefaults() (map[string]string, error) {
	data, err := files.ReadFile("process_defaults.txt")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fn, what, _ := strings.Cut(line, "\t")
		out[fn] = what
	}
	return out, nil
}

// dispatchers are the runtime's functions that call a Java method on
// their argument by dynamic dispatch. A template that applies one to
// $recv reaches the receiver type's own method, not every
// implementation.
var dispatchers = map[string]string{"rt/java.ToString": "ToString", "rt/java.HashCode": "HashCode", "rt/java.Equals": "Equals"}

var (
	templateRecvDispatch = regexp.MustCompile(`\b([a-z]\w*)\.([A-Z]\w*)\(\$recv\b`)
	templateCall         = regexp.MustCompile(`\b([a-z]\w*)\.([A-Z]\w*)\b`)
	templateMethod       = regexp.MustCompile(`\$recv\.([A-Z]\w*)\b`)
	bareMethod           = regexp.MustCompile(`^[A-Z]\w*$`)
)

// MemberGo returns the runtime functions a member's Go may run, by key
// ("rt/java.StringFormatDefault", "rt/java.Date.ToString"): the
// functions its template names, the methods it calls on the receiver,
// and the receiver type's method named as the member is (toString,
// ToString), which java.ToString($recv) and the like dispatch to.
func (m *Model) MemberGo(t ModelType, member string, mm ModelMember) []string {
	var out []string
	recv := ""
	if t.Go != "" {
		if q, name, ok := strings.Cut(strings.TrimPrefix(t.Go, "*"), "."); ok {
			if path, ok := m.Imports[q]; ok {
				recv = path + "." + name + "."
			}
		}
	}
	if recv != "" {
		if bareMethod.MatchString(mm.Go) {
			out = append(out, recv+mm.Go)
		}
		for _, sm := range templateMethod.FindAllStringSubmatch(mm.Go, -1) {
			out = append(out, recv+sm[1])
		}
		if name, _, _ := strings.Cut(member, "("); name != "" && name[0] >= 'a' && name[0] <= 'z' {
			out = append(out, recv+strings.ToUpper(name[:1])+name[1:])
		}
	}
	onRecv := map[string]bool{}
	for _, sm := range templateRecvDispatch.FindAllStringSubmatch(mm.Go, -1) {
		if path, ok := m.Imports[sm[1]]; ok && recv != "" {
			if method, ok := dispatchers[path+"."+sm[2]]; ok {
				onRecv[path+"."+sm[2]] = true
				out = append(out, recv+method)
			}
		}
	}
	for _, sm := range templateCall.FindAllStringSubmatch(mm.Go, -1) {
		if path, ok := m.Imports[sm[1]]; ok {
			fn := path + "." + sm[2]
			if onRecv[fn] && strings.Count(mm.Go, sm[0]+"(") == strings.Count(mm.Go, sm[0]+"($recv") {
				continue // applied to $recv only: the receiver's own method
			}
			out = append(out, fn)
		}
	}
	return out
}

// markProcessDefaults derives `workflow: forbidden` for the members
// whose Go reads a process default, recording what in Reads.
func (m *Model) markProcessDefaults(reads map[string]string) {
	for _, t := range m.Types {
		for name, mm := range t.Members {
			var what []string
			for _, fn := range m.MemberGo(t, name, mm) {
				if r, ok := reads[fn]; ok {
					what = append(what, strings.Split(r, ", ")...)
				}
			}
			if len(what) == 0 {
				continue
			}
			sort.Strings(what)
			what = compactStrings(what)
			mm.Reads = strings.Join(what, ", ")
			mm.Workflow = "forbidden"
			t.Members[name] = mm
		}
	}
}

func compactStrings(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
