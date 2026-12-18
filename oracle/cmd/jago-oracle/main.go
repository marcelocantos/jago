// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command jago-oracle records what a service does and judges a second
// implementation against it. See oracle/README.md.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/compare"
	"github.com/marcelocantos/jago/oracle/internal/deps"
	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
	"github.com/marcelocantos/jago/oracle/internal/runner"
	"github.com/marcelocantos/jago/oracle/internal/show"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// version is the oracle's version.
const version = "0.1.0"

// Exit statuses.
const (
	exitOK    = 0
	exitDiff  = 1 // differences found
	exitError = 2 // could not judge, or bad usage
)

//go:embed agent-guide.md
var agentGuide string

const usage = `jago-oracle records what a service does and names every difference in a
second implementation.

Usage:
  jago-oracle record --suite S --stand J --out DIR [--case NAME]...
  jago-oracle noise  --suite S --stand J --ref DIR --out FILE [--controls N]
  jago-oracle replay --suite S --stand C --ref DIR --noise FILE --report R [--repeat=false]
  jago-oracle compare --suite S --ref DIR --cand DIR --noise FILE --report R [--repeat DIR]
  jago-oracle selfcheck --suite S --ref DIR --noise FILE
  jago-oracle expect --report R --case C --channel CH
  jago-oracle show PATH          (a recording directory, case file, noise file or report)
  jago-oracle clean              (remove containers left by oracle processes that have gone)
  jago-oracle --version | --help | --help-agent

Exit status: 0 no difference; 1 differences; 2 could not judge or bad usage.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitError
	}
	switch args[0] {
	case "--version", "-version", "version":
		fmt.Fprintln(stdout, "jago-oracle", version)
		return exitOK
	case "--help", "-help", "-h", "help":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "--help-agent", "-help-agent":
		fmt.Fprint(stdout, usage)
		fmt.Fprintln(stdout)
		fmt.Fprint(stdout, agentGuide)
		return exitOK
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runner.Tool = "jago-oracle " + version
	var err error
	code := exitOK
	switch args[0] {
	case "record":
		err = cmdRecord(ctx, args[1:], stderr)
	case "noise":
		err = cmdNoise(ctx, args[1:], stderr)
	case "replay":
		code, err = cmdReplay(ctx, args[1:], stdout, stderr)
	case "compare":
		code, err = cmdCompare(args[1:], stdout)
	case "selfcheck":
		code, err = cmdSelfCheck(args[1:], stdout)
	case "expect":
		code, err = cmdExpect(args[1:], stdout)
	case "show":
		if len(args) != 2 {
			err = usageError("show takes one path")
		} else {
			err = show.Path(stdout, args[1])
		}
	case "clean":
		err = cmdClean(ctx, stdout)
	default:
		err = usageError("unknown command " + args[0])
	}
	if err != nil {
		fmt.Fprintln(stderr, "jago-oracle:", err)
		var ue usageError
		if errors.As(err, &ue) {
			fmt.Fprint(stderr, usage)
		}
		return exitError
	}
	return code
}

type usageError string

func (u usageError) Error() string { return string(u) }

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func need(vals map[string]string) error {
	for k, v := range vals {
		if v == "" {
			return usageError("--" + k + " is required")
		}
	}
	return nil
}

// loadRecording reads a recording for judging: every statement is
// classified by the current rule, whichever oracle recorded it.
func loadRecording(dir string) (*model.Manifest, map[string]*model.Case, error) {
	m, cases, err := model.LoadRecording(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cases {
		project.Reclassify(c)
	}
	return m, cases, nil
}

func load(suitePath, standPath string) (*suite.Suite, *suite.Stand, error) {
	s, err := suite.LoadSuite(suitePath)
	if err != nil {
		return nil, nil, err
	}
	for _, w := range s.Warnings {
		fmt.Fprintf(os.Stderr, "jago-oracle: warning: %s; the case will be an error in every report\n", w)
	}
	if standPath == "" {
		return s, nil, nil
	}
	st, err := suite.LoadStand(standPath)
	if err != nil {
		return nil, nil, err
	}
	return s, st, nil
}

func cmdRecord(ctx context.Context, args []string, stderr io.Writer) error {
	fs := newFlags("record")
	suitePath := fs.String("suite", "", "suite file")
	standPath := fs.String("stand", "", "stand file")
	out := fs.String("out", "", "recording directory")
	var cases multi
	fs.Var(&cases, "case", "case to run (repeatable)")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	if err := need(map[string]string{"suite": *suitePath, "stand": *standPath, "out": *out}); err != nil {
		return err
	}
	s, st, err := load(*suitePath, *standPath)
	if err != nil {
		return err
	}
	m, err := runner.Record(ctx, &runner.Args{Suite: s, Stand: st, Out: *out, Cases: cases, CheckExpect: true, Log: stderr})
	if err != nil {
		return err
	}
	_, recs, err := model.LoadRecording(*out)
	if err != nil {
		return err
	}
	var bad []string
	for _, name := range m.Cases {
		if recs[name].Error != "" {
			bad = append(bad, name)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("recorded to %s, but these cases could not be recorded: %s", *out, strings.Join(bad, ", "))
	}
	fmt.Fprintf(stderr, "jago-oracle: recorded %d cases to %s\n", len(m.Cases), *out)
	return nil
}

func cmdNoise(ctx context.Context, args []string, stderr io.Writer) error {
	fs := newFlags("noise")
	suitePath := fs.String("suite", "", "suite file")
	standPath := fs.String("stand", "", "stand file")
	ref := fs.String("ref", "", "reference recording")
	out := fs.String("out", "", "noise file")
	controls := fs.Int("controls", 2, "control runs (at least 1; the reference makes the total at least 2)")
	keep := fs.String("controls-dir", "", "where control recordings go (default: <out>.controls)")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	if err := need(map[string]string{"suite": *suitePath, "stand": *standPath, "ref": *ref, "out": *out}); err != nil {
		return err
	}
	if *controls < 1 {
		return usageError("--controls must be at least 1")
	}
	s, st, err := load(*suitePath, *standPath)
	if err != nil {
		return err
	}
	refMan, refCases, err := loadRecording(*ref)
	if err != nil {
		return err
	}
	dir := *keep
	if dir == "" {
		dir = *out + ".controls"
	}
	var ctrlCases []map[string]*model.Case
	var ctrlDirs []string
	for i := 1; i <= *controls; i++ {
		d := filepath.Join(dir, fmt.Sprintf("control-%d", i))
		fmt.Fprintf(stderr, "jago-oracle: control run %d of %d → %s\n", i, *controls, d)
		if _, err := runner.Record(ctx, &runner.Args{Suite: s, Stand: st, Out: d, Cases: refMan.Cases, CheckExpect: true, Log: stderr}); err != nil {
			return fmt.Errorf("control run %d: %w", i, err)
		}
		_, cs, err := loadRecording(d)
		if err != nil {
			return err
		}
		ctrlCases = append(ctrlCases, cs)
		ctrlDirs = append(ctrlDirs, d)
	}
	n := &model.Noise{Tool: runner.Tool, Suite: s.Name, Stand: st.Name, Runs: 1 + *controls, Controls: ctrlDirs,
		Cases: map[string]*model.CaseNoise{}, Errors: map[string]string{}}
	opts := project.OptionsFor(s)
	for _, name := range refMan.Cases {
		ref := refCases[name]
		if ref.Error != "" {
			n.Errors[name] = "reference: " + firstLine(ref.Error)
			continue
		}
		var cs []*model.Case
		for i, cc := range ctrlCases {
			c := cc[name]
			if c.Error != "" {
				n.Errors[name] = fmt.Sprintf("control %d: %s", i+1, firstLine(c.Error))
				break
			}
			cs = append(cs, c)
		}
		if n.Errors[name] != "" {
			continue
		}
		cn, errs := compare.DeriveNoise(ref, cs, opts)
		wctl, werrs := compare.WorkflowControl(ref, cs)
		errs = append(errs, werrs...)
		if len(errs) > 0 {
			// Not noise: the reference is not reproducible here. The case
			// is an error on every replay until the suite is fixed.
			for _, e := range errs {
				fmt.Fprintf(stderr, "jago-oracle: %s: not reproducible: %s\n", name, e)
			}
			n.Errors[name] = "the reference is not reproducible between identical runs: " + strings.Join(errs, "; ")
			continue
		}
		cn.WorkflowControl = wctl
		n.Cases[name] = cn
	}
	if len(n.Errors) == 0 {
		n.Errors = nil
	}
	if err := model.WriteJSON(*out, n); err != nil {
		return err
	}
	if len(n.Errors) > 0 {
		return fmt.Errorf("noise written to %s, but %d cases are not reproducible and cannot be judged: %s",
			*out, len(n.Errors), strings.Join(model.SortedKeys(n.Errors), ", "))
	}
	fmt.Fprintf(stderr, "jago-oracle: noise from %d runs written to %s\n", n.Runs, *out)
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func cmdReplay(ctx context.Context, args []string, stdout, stderr io.Writer) (int, error) {
	fs := newFlags("replay")
	suitePath := fs.String("suite", "", "suite file")
	standPath := fs.String("stand", "", "candidate stand file")
	ref := fs.String("ref", "", "reference recording")
	noisePath := fs.String("noise", "", "noise file")
	reportPath := fs.String("report", "", "report file")
	recDir := fs.String("recording", "", "where the candidate's recording goes (default: <report>.recording)")
	repeat := fs.Bool("repeat", true, "run the cases with generated values a second time and require fresh values (D24)")
	if err := fs.Parse(args); err != nil {
		return exitError, usageError(err.Error())
	}
	if err := need(map[string]string{"suite": *suitePath, "stand": *standPath, "ref": *ref, "noise": *noisePath, "report": *reportPath}); err != nil {
		return exitError, err
	}
	s, st, err := load(*suitePath, *standPath)
	if err != nil {
		return exitError, err
	}
	refMan, refCases, err := loadRecording(*ref)
	if err != nil {
		return exitError, err
	}
	var noise model.Noise
	if err := model.ReadJSON(*noisePath, &noise); err != nil {
		return exitError, err
	}
	dir := *recDir
	if dir == "" {
		dir = *reportPath + ".recording"
	}
	start := time.Now()
	if _, err := runner.Record(ctx, &runner.Args{Suite: s, Stand: st, Out: dir, Cases: refMan.Cases, Reference: refCases, Log: stderr}); err != nil {
		return exitError, err
	}
	fmt.Fprintf(stderr, "jago-oracle: candidate recorded in %.0fs → %s\n", time.Since(start).Seconds(), dir)
	repeatDir := ""
	if *repeat {
		cases := compare.RepeatCases(&noise, refMan.Cases)
		_, first, err := model.LoadRecording(dir)
		if err != nil {
			return exitError, err
		}
		cases = slices.DeleteFunc(cases, func(name string) bool {
			return first[name] != nil && (first[name].TxStopStep != nil || timedOut(first[name]))
		})
		if len(cases) > 0 {
			repeatDir = dir + ".repeat"
			start := time.Now()
			fmt.Fprintf(stderr, "jago-oracle: second candidate run of %d cases with generated values → %s\n", len(cases), repeatDir)
			if _, err := runner.Record(ctx, &runner.Args{Suite: s, Stand: st, Out: repeatDir, Cases: cases, Reference: refCases, Log: stderr}); err != nil {
				return exitError, err
			}
			fmt.Fprintf(stderr, "jago-oracle: second run recorded in %.0fs\n", time.Since(start).Seconds())
		}
	}
	return compareDirs(s, *ref, dir, repeatDir, &noise, *reportPath, stdout)
}

// timedOut reports whether a request of a candidate's case timed out: the
// case fails on that, and a second run would only wait it out again.
func timedOut(c *model.Case) bool {
	if c == nil {
		return false
	}
	for _, ex := range c.HTTP {
		if ex.TransportError == "timed out" {
			return true
		}
	}
	return false
}

func cmdCompare(args []string, stdout io.Writer) (int, error) {
	fs := newFlags("compare")
	suitePath := fs.String("suite", "", "suite file")
	ref := fs.String("ref", "", "reference recording")
	cand := fs.String("cand", "", "candidate recording")
	noisePath := fs.String("noise", "", "noise file")
	reportPath := fs.String("report", "", "report file")
	repeatDir := fs.String("repeat", "", "the candidate's second recording of the cases with generated values (optional)")
	if err := fs.Parse(args); err != nil {
		return exitError, usageError(err.Error())
	}
	if err := need(map[string]string{"suite": *suitePath, "ref": *ref, "cand": *cand, "noise": *noisePath, "report": *reportPath}); err != nil {
		return exitError, err
	}
	s, _, err := load(*suitePath, "")
	if err != nil {
		return exitError, err
	}
	var noise model.Noise
	if err := model.ReadJSON(*noisePath, &noise); err != nil {
		return exitError, err
	}
	return compareDirs(s, *ref, *cand, *repeatDir, &noise, *reportPath, stdout)
}

func compareDirs(s *suite.Suite, refDir, candDir, repeatDir string, noise *model.Noise, reportPath string, stdout io.Writer) (int, error) {
	refMan, refCases, err := loadRecording(refDir)
	if err != nil {
		return exitError, err
	}
	candMan, candCases, err := loadRecording(candDir)
	if err != nil {
		return exitError, err
	}
	if noise.Suite != s.Name || refMan.Suite != s.Name || candMan.Suite != s.Name {
		return exitError, fmt.Errorf("suite mismatch: suite %q, reference %q, candidate %q, noise %q", s.Name, refMan.Suite, candMan.Suite, noise.Suite)
	}
	if noise.Stand != refMan.Stand {
		return exitError, fmt.Errorf("the noise file was derived from stand %q but the reference was recorded from %q", noise.Stand, refMan.Stand)
	}
	var repeat map[string]*model.Case
	if repeatDir != "" {
		repMan, rc, err := loadRecording(repeatDir)
		if err != nil {
			return exitError, err
		}
		if repMan.Stand != candMan.Stand {
			return exitError, fmt.Errorf("the second run was recorded from stand %q, the candidate from %q", repMan.Stand, candMan.Stand)
		}
		repeat = rc
	}
	rep := compare.Compare(&compare.CompareArgs{
		Suite: s.Name, Reference: refMan.Stand + " (" + refDir + ")", Candidate: candMan.Stand + " (" + candDir + ")",
		Ref: refCases, RefOrder: refMan.Cases, Cand: candCases, Repeat: repeat, RepeatDir: repeatDir,
		Noise: noise, Options: project.OptionsFor(s),
	})
	rep.Tool = runner.Tool
	if err := model.WriteJSON(reportPath, rep); err != nil {
		return exitError, err
	}
	show.Report(stdout, rep)
	switch rep.Result {
	case model.ResultPass:
		return exitOK, nil
	case model.ResultFail:
		return exitDiff, nil
	}
	return exitError, nil
}

func cmdClean(ctx context.Context, stdout io.Writer) error {
	ids, err := deps.Orphans(ctx)
	if err != nil {
		return err
	}
	if err := deps.Remove(ctx, ids); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "removed %d orphaned %s containers\n", len(ids), deps.Label)
	return nil
}

// cmdSelfCheck mutates the reference on every channel and checks the
// comparator notices each mutation and passes an identical copy.
func cmdSelfCheck(args []string, stdout io.Writer) (int, error) {
	fs := newFlags("selfcheck")
	suitePath := fs.String("suite", "", "suite file")
	ref := fs.String("ref", "", "reference recording")
	noisePath := fs.String("noise", "", "noise file")
	if err := fs.Parse(args); err != nil {
		return exitError, usageError(err.Error())
	}
	if err := need(map[string]string{"suite": *suitePath, "ref": *ref, "noise": *noisePath}); err != nil {
		return exitError, err
	}
	s, _, err := load(*suitePath, "")
	if err != nil {
		return exitError, err
	}
	man, cases, err := loadRecording(*ref)
	if err != nil {
		return exitError, err
	}
	var noise model.Noise
	if err := model.ReadJSON(*noisePath, &noise); err != nil {
		return exitError, err
	}
	ms := compare.SelfCheck(cases, man.Cases, &noise, project.OptionsFor(s))
	bad := 0
	for _, m := range ms {
		ok := m.Noticed
		if m.Channel == "*" {
			ok = !m.Noticed
		}
		status := "ok  "
		if m.NA {
			status, ok = "n/a ", true
		}
		if !ok {
			status = "MISS"
			bad++
		}
		on := ""
		switch {
		case m.On != "" && m.Channel == "semantic":
			on = " (reported on " + m.On + ")"
		case m.On != "" && m.On != m.Channel:
			on = " (reported on " + m.On + " instead)"
		}
		fmt.Fprintf(stdout, "%s %-30s %-9s %s%s\n", status, m.Case, m.Channel, m.What, on)
	}
	fmt.Fprintf(stdout, "selfcheck: %d checks, %d missed\n", len(ms), bad)
	if bad > 0 {
		return exitDiff, nil
	}
	return exitOK, nil
}

// cmdExpect checks that a report failed and names a difference on a
// channel of a case: the negative control's assertion.
func cmdExpect(args []string, stdout io.Writer) (int, error) {
	fs := newFlags("expect")
	reportPath := fs.String("report", "", "report file")
	caseName := fs.String("case", "", "case that must differ")
	channel := fs.String("channel", "", "channel that must differ")
	if err := fs.Parse(args); err != nil {
		return exitError, usageError(err.Error())
	}
	if err := need(map[string]string{"report": *reportPath, "case": *caseName, "channel": *channel}); err != nil {
		return exitError, err
	}
	var r model.Report
	if err := model.ReadJSON(*reportPath, &r); err != nil {
		return exitError, err
	}
	if r.Result != model.ResultFail {
		return exitDiff, fmt.Errorf("report result is %s, not fail", r.Result)
	}
	for _, c := range r.Cases {
		if c.Case != *caseName {
			continue
		}
		for _, d := range c.Differences {
			if d.Channel == *channel {
				fmt.Fprintf(stdout, "expected difference found: case %s, operation %s, channel %s, item %d, step %s, at %s: expected %v, actual %v\n",
					c.Case, c.Operation, d.Channel, d.Index, d.Step, d.Path, d.Expected, d.Actual)
				return exitOK, nil
			}
		}
	}
	return exitDiff, fmt.Errorf("report has no difference on channel %s of case %s", *channel, *caseName)
}
