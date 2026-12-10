// Compare wiring.Evaluate and wiring.EvaluateOpen on the candidates of
// real corpus jars. Where EvaluateOpen has not yet returned Undecided,
// the two must agree. Evaluate stops at the first guard it cannot
// answer; that candidate must be Undecided (or the run is a mismatch).
package main

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/wiring"
)

func main() {
	jobs := []struct {
		name string
		jar  string
		args []string
	}{
		{"spring-petclinic default", "/Volumes/Storage/worktrees/jago-census/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar", nil},
		{"spring-petclinic postgres", "/Volumes/Storage/worktrees/jago-census/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar", []string{"--spring.profiles.active=postgres"}},
		{"spring-petclinic-rest h2", "/Volumes/Storage/worktrees/jago-census/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar", nil},
		{"spring-petclinic-rest postgres", "/Volumes/Storage/worktrees/jago-census/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar", []string{"--spring.profiles.active=postgres"}},
		{"eladmin dev", "/Volumes/Storage/worktrees/jago-census/eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar", nil},
		{"eladmin prod", "/Volumes/Storage/worktrees/jago-census/eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar", []string{"--spring.profiles.active=prod"}},
	}
	for _, job := range jobs {
		if err := compare(job.name, job.jar, job.args); err != nil {
			fmt.Printf("FAIL %s: %v\n", job.name, err)
		}
	}
}

func compare(name, jar string, args []string) error {
	app, err := appjar.Load(jar, nil)
	if err != nil {
		return err
	}
	ix := &spring.Index{App: app}
	u := ix.Candidates()
	env, err := environment(app, args)
	if err != nil {
		return err
	}
	cands := u.Candidates
	openCtx := &wiring.Context{Env: env, WebApplication: u.WebApplication, Conditions: wiring.Builtin(), Gates: u.Gates}
	open := openCtx.EvaluateOpen(cands)
	evalCtx := &wiring.Context{Env: env, WebApplication: u.WebApplication, Conditions: wiring.Builtin(), Gates: u.Gates}
	var traces []wiring.Trace
	var evalErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				evalErr = fmt.Errorf("panic: %v", r)
			}
		}()
		traces, evalErr = evalCtx.Evaluate(cands)
	}()

	counts := map[wiring.Outcome]int{}
	firstUndecided := -1
	for i, t := range open {
		counts[t.Outcome]++
		if t.Outcome == wiring.Undecided && firstUndecided < 0 {
			firstUndecided = i
		}
	}
	mismatches := 0
	limit := len(traces)
	if firstUndecided >= 0 && firstUndecided < limit {
		limit = firstUndecided
	}
	for i := 0; i < limit && i < len(open); i++ {
		got := open[i].Outcome == wiring.Registered
		if got != traces[i].Registered || open[i].Outcome == wiring.Undecided {
			mismatches++
			if mismatches <= 8 {
				fmt.Printf("  mismatch %s #%d %s open=%s evaluate_registered=%v\n", name, i, open[i].Candidate.Name, open[i].Outcome, traces[i].Registered)
			}
		}
	}
	// The candidate Evaluate could not answer, if it stopped inside the list.
	stopped := ""
	if evalErr != nil && len(traces) < len(cands) {
		stopped = cands[len(traces)].Name
		ot := open[len(traces)].Outcome
		if ot != wiring.Undecided {
			mismatches++
			fmt.Printf("  mismatch %s evaluate stopped at %s (%v) but open=%s\n", name, stopped, evalErr, ot)
		}
	}
	fmt.Printf("%s candidates=%d open absent=%d registered=%d undecided=%d evaluate_traces=%d first_undecided=%d mismatches=%d stop=%q err=%v\n",
		name, len(cands), counts[wiring.Absent], counts[wiring.Registered], counts[wiring.Undecided], len(traces), firstUndecided, mismatches, stopped, evalErr)
	return nil
}

func environment(app *appjar.App, args []string) (*config.Environment, error) {
	resources := fstest.MapFS{}
	for p, data := range app.Resources {
		if strings.HasPrefix(p, "BOOT-INF/") || p == "META-INF/MANIFEST.MF" {
			continue
		}
		resources[p] = &fstest.MapFile{Data: data}
	}
	dir, err := os.MkdirTemp("", "jago-t7-evalopen-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var env *config.Environment
	err = nil
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		env, err = config.Load(&config.Args{Dir: dir, Classpath: resources, Args: args})
	}()
	if err != nil {
		return nil, err
	}
	_ = fs.ErrNotExist
	return env, nil
}
