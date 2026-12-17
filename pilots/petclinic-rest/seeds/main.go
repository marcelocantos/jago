// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command seeds replays the PetClinic REST suite against the generated
// binary, and against copies of it with one seeded fault each, and says
// which faults the oracle caught (target T29.1).
//
// A seed is a text edit to a copy of the generated Go: a wrong status, a
// dropped role check, a changed statement, a reordered pair of
// statements, a changed bind, a transaction that commits where it must
// roll back. The copy is built, the cases of the operations the seed
// belongs to are replayed against it through the hybrid stand
// (pilots/petclinic-rest/stand-go.yaml), and the report is compared with
// the report of the unmodified binary on the same cases: a seed is
// caught when some case that passed unmodified fails, or fails at a
// position the unmodified run did not differ at.
//
// Usage, from the repository root (README.md of this directory has the
// whole command):
//
//	seeds -mode baseline|seeds -tree <generated output dir> -plan <jago build -plan file> ...
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// laneGo is the plan's lane of an operation that converts. The twelve
// operations of T29.2 stay on the Java lane in this build, and their
// cases wait for T29.2's review: a case is replayed when its label
// matches an operation of this lane.
const laneGo = "go"

type planOp struct {
	Name   string `json:"name"`
	Class  string `json:"class"`
	Method string `json:"method"`
	Lane   string `json:"lane"`
}

type plan struct {
	Operations []planOp `json:"operations"`
}

type suiteCase struct {
	Name      string `yaml:"name"`
	Operation string `yaml:"operation"`
}

type report struct {
	Result string `json:"result"`
	Cases  []struct {
		Case        string `json:"case"`
		Operation   string `json:"operation"`
		Result      string `json:"result"`
		Differences []struct {
			Channel string `json:"channel"`
			Step    string `json:"step"`
			Index   int    `json:"index"`
			Path    string `json:"path"`
			More    int    `json:"more"`
		} `json:"differences"`
	} `json:"cases"`
}

// errNotApplicable is a seed the generated code gives no place for; the
// result says so instead of counting it caught or missed.
var errNotApplicable = errors.New("not applicable")

type seed struct {
	name string
	kind string
	// ops are labels of plan operations ("GET /api/owners"), whose cases
	// the seed is replayed on.
	ops  []string
	want string // the channel the fault should show on
	edit func(t *tree) error
}

type config struct {
	mode, tree, planFile, suite, ref, oracle, stand, work, out, baseline, only, cases string
	jobs                                                                              int
	repeat                                                                            bool
}

func main() {
	var c config
	flag.StringVar(&c.mode, "mode", "seeds", "baseline or seeds")
	flag.StringVar(&c.tree, "tree", "", "the generated output directory (jago-out/petclinic)")
	flag.StringVar(&c.planFile, "plan", "", "the file jago build -plan wrote")
	flag.StringVar(&c.suite, "suite", "corpus/suites/spring-petclinic-rest/suite.yaml", "")
	flag.StringVar(&c.ref, "ref", "corpus/suites/spring-petclinic-rest/reference", "")
	flag.StringVar(&c.oracle, "oracle", "bin/jago-oracle", "")
	flag.StringVar(&c.stand, "stand", "pilots/petclinic-rest/stand-go.yaml", "")
	flag.StringVar(&c.work, "work", "", "scratch directory for the copies")
	flag.StringVar(&c.out, "out", "", "baseline: the replay report; seeds: the results JSON")
	flag.StringVar(&c.baseline, "baseline", "", "seeds: the baseline report")
	flag.StringVar(&c.only, "only", "", "seeds: run only seeds whose name contains this")
	flag.StringVar(&c.cases, "cases", "", "baseline: replay only these cases (comma separated) and keep the recording")
	flag.IntVar(&c.jobs, "j", 2, "seeds replayed at once")
	flag.BoolVar(&c.repeat, "repeat", false, "baseline: keep the second candidate run (the committed report keeps it)")
	flag.Parse()
	for _, a := range []string{c.tree, c.planFile, c.work, c.out} {
		if a == "" {
			fmt.Fprintln(os.Stderr, "seeds: -tree, -plan, -work and -out are required")
			os.Exit(2)
		}
	}
	var err error
	switch c.mode {
	case "baseline":
		err = baseline(&c)
	case "seeds":
		err = runSeeds(&c)
	default:
		err = fmt.Errorf("unknown -mode %q", c.mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "seeds:", err)
		os.Exit(2)
	}
}

// ---- cases of the operations that convert

func loadPlan(file string) (*plan, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var p plan
	return &p, json.Unmarshal(b, &p)
}

func loadSuite(file string) ([]suiteCase, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var s struct {
		Cases []suiteCase `yaml:"cases"`
	}
	return s.Cases, yaml.Unmarshal(b, &s)
}

// labelPattern turns a plan label ("PUT /api/pets/{petId}") into the
// pattern of a case's operation ("PUT /petclinic/api/pets/3", with or
// without the template).
func labelPattern(label string) *regexp.Regexp {
	method, path, _ := strings.Cut(label, " ")
	var b strings.Builder
	for _, part := range regexp.MustCompile(`\{[^}]*\}`).Split(path, -1) {
		if b.Len() > 0 {
			b.WriteString(`[^/]+`)
		}
		b.WriteString(regexp.QuoteMeta(part))
	}
	return regexp.MustCompile("^" + method + " /petclinic" + b.String() + "/?$")
}

func casesOf(cases []suiteCase, labels []string) []string {
	var out []string
	for _, c := range cases {
		for _, l := range labels {
			if labelPattern(l).MatchString(c.Operation) {
				out = append(out, c.Name)
				break
			}
		}
	}
	return out
}

func goLabels(p *plan) []string {
	var out []string
	for _, o := range p.Operations {
		if o.Lane == laneGo {
			out = append(out, o.Name)
		}
	}
	return out
}

// subsetRef writes a reference holding only the named cases.
func subsetRef(ref, dst string, names []string) (noise string, err error) {
	os.RemoveAll(dst)
	if err := os.MkdirAll(filepath.Join(dst, "cases"), 0o755); err != nil {
		return "", err
	}
	var man map[string]any
	if err := readJSON(filepath.Join(ref, "manifest.json"), &man); err != nil {
		return "", err
	}
	man["cases"] = names
	if err := writeJSON(filepath.Join(dst, "manifest.json"), man); err != nil {
		return "", err
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(ref, "cases", n+".json"))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dst, "cases", n+".json"), b, 0o644); err != nil {
			return "", err
		}
	}
	var nz map[string]any
	if err := readJSON(filepath.Join(ref, "noise.json"), &nz); err != nil {
		return "", err
	}
	all, _ := nz["cases"].(map[string]any)
	keep := map[string]any{}
	for _, n := range names {
		keep[n] = all[n]
	}
	nz["cases"] = keep
	noise = filepath.Join(dst, "noise.json")
	return noise, writeJSON(noise, nz)
}

func readJSON(file string, v any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(file string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o644)
}

// ---- running

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

// build copies the tree, applies the edit when there is one, and builds
// the binary; the path of the binary is returned.
func build(c *config, dir string, edit func(t *tree) error) (string, error) {
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// The tree's own bin/ and the Go build outputs are not part of the copy.
	cp := exec.Command("rsync", "-a", "--exclude", "bin/", "--exclude", ".git/", c.tree+"/", dir+"/")
	if out, err := cp.CombinedOutput(); err != nil {
		return "", fmt.Errorf("copy: %v\n%s", err, out)
	}
	if edit != nil {
		if err := edit(&tree{dir: dir}); err != nil {
			return "", err
		}
	}
	bin := filepath.Join(dir, "bin", "petclinic")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %v\n%s", err, out)
	}
	return bin, nil
}

// replay runs the oracle on the cases of ref against the binary.
func replay(c *config, bin, ref, noise, reportFile string, repeat bool) (*report, error) {
	args := []string{"replay", "--suite", absPath(c.suite), "--stand", absPath(c.stand), "--ref", ref, "--noise", noise, "--report", reportFile}
	if !repeat {
		args = append(args, "--repeat=false")
	}
	cmd := exec.Command(absPath(c.oracle), args...)
	cmd.Env = append(os.Environ(), "PETCLINIC_GO="+bin)
	logf, err := os.Create(reportFile + ".log")
	if err != nil {
		return nil, err
	}
	defer logf.Close()
	cmd.Stdout, cmd.Stderr = logf, logf
	// Exit 1 is differences and 2 is "could not judge"; the report tells
	// them apart, so only a missing report is an error here.
	_ = cmd.Run()
	var r report
	if err := readJSON(reportFile, &r); err != nil {
		return nil, fmt.Errorf("no report from the oracle (see %s.log): %w", reportFile, err)
	}
	// The recordings hold the candidate's own logs, which say why a case
	// errored; they stay then.
	if r.Result != "error" && c.cases == "" {
		os.RemoveAll(reportFile + ".recording")
		os.RemoveAll(reportFile + ".recording.repeat")
	}
	return &r, nil
}

func baseline(c *config) error {
	p, err := loadPlan(c.planFile)
	if err != nil {
		return err
	}
	cases, err := loadSuite(c.suite)
	if err != nil {
		return err
	}
	names := casesOf(cases, goLabels(p))
	if c.cases != "" {
		names = strings.Split(c.cases, ",")
	}
	fmt.Printf("baseline: %d cases of the %d converted operations\n", len(names), len(goLabels(p)))
	ref := filepath.Join(c.work, "baseline-ref")
	noise, err := subsetRef(c.ref, ref, names)
	if err != nil {
		return err
	}
	bin, err := build(c, filepath.Join(c.work, "baseline"), nil)
	if err != nil {
		return err
	}
	r, err := replay(c, bin, ref, noise, absPath(c.out), c.repeat)
	if err != nil {
		return err
	}
	for _, cs := range r.Cases {
		if cs.Result != "pass" {
			fmt.Printf("  %-5s %s\n", cs.Result, cs.Case)
		}
	}
	fmt.Printf("baseline: %s\n", r.Result)
	return nil
}

type seedResult struct {
	Seed     string   `json:"seed"`
	Kind     string   `json:"kind"`
	Ops      []string `json:"operations"`
	Want     string   `json:"expectedChannel"`
	Verdict  string   `json:"verdict"` // caught, missed, not applicable, error
	Channels []string `json:"channels,omitempty"`
	Cases    []string `json:"casesFailing,omitempty"`
	Replayed int      `json:"casesReplayed"`
	Detail   string   `json:"detail,omitempty"`
}

func runSeeds(c *config) error {
	if c.baseline == "" {
		return errors.New("-baseline is required in seeds mode")
	}
	p, err := loadPlan(c.planFile)
	if err != nil {
		return err
	}
	suite, err := loadSuite(c.suite)
	if err != nil {
		return err
	}
	var base report
	if err := readJSON(c.baseline, &base); err != nil {
		return err
	}
	baseDiff := map[string]string{}
	baseResult := map[string]string{}
	for _, cs := range base.Cases {
		baseResult[cs.Case] = cs.Result
		if len(cs.Differences) > 0 {
			d := cs.Differences[0]
			baseDiff[cs.Case] = fmt.Sprintf("%s|%s|%d|%s", d.Channel, d.Step, d.Index, d.Path)
		}
	}
	all := allSeeds(p)
	var todo []seed
	for _, s := range all {
		if c.only == "" || strings.Contains(s.name, c.only) {
			todo = append(todo, s)
		}
	}
	fmt.Printf("seeds: %d of %d\n", len(todo), len(all))
	results := make([]seedResult, len(todo))
	var wg sync.WaitGroup
	sem := make(chan struct{}, c.jobs)
	for i, s := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res := seedResult{Seed: s.name, Kind: s.kind, Ops: s.ops, Want: s.want}
			names := casesOf(suite, s.ops)
			res.Replayed = len(names)
			dir := filepath.Join(c.work, s.name)
			bin, err := build(c, dir, s.edit)
			switch {
			case errors.Is(err, errNotApplicable):
				res.Verdict, res.Detail = "not applicable", err.Error()
			case err != nil:
				res.Verdict, res.Detail = "error", err.Error()
			case len(names) == 0:
				res.Verdict, res.Detail = "error", "no case covers the operations"
			default:
				ref := filepath.Join(dir, "ref")
				var noise string
				if noise, err = subsetRef(c.ref, ref, names); err == nil {
					var r *report
					if r, err = replay(c, bin, ref, noise, filepath.Join(dir, "report.json"), false); err == nil {
						judge(&res, r, baseResult, baseDiff)
					}
				}
				if err != nil {
					res.Verdict, res.Detail = "error", err.Error()
				}
			}
			results[i] = res
			fmt.Printf("%-9s %-34s %s\n", res.Verdict, s.name, strings.Join(res.Channels, ","))
			os.RemoveAll(filepath.Join(dir, "bin"))
		}()
	}
	wg.Wait()
	sort.Slice(results, func(i, j int) bool { return results[i].Seed < results[j].Seed })
	counts := map[string]int{}
	for _, r := range results {
		counts[r.Verdict]++
	}
	fmt.Printf("seeds: %d caught, %d missed, %d not applicable, %d errors\n", counts["caught"], counts["missed"], counts["not applicable"], counts["error"])
	return writeJSON(absPath(c.out), results)
}

// judge decides a seed from its report: a case that passed unmodified
// and fails, or one that fails at another position than before.
func judge(res *seedResult, r *report, baseResult, baseDiff map[string]string) {
	res.Verdict = "missed"
	chans := map[string]bool{}
	for _, cs := range r.Cases {
		if cs.Result == "pass" {
			continue
		}
		if cs.Result == "error" {
			res.Verdict, res.Detail = "error", "the oracle could not judge "+cs.Case
			return
		}
		moved := baseResult[cs.Case] == "pass"
		for _, d := range cs.Differences {
			key := fmt.Sprintf("%s|%s|%d|%s", d.Channel, d.Step, d.Index, d.Path)
			if key != baseDiff[cs.Case] || baseResult[cs.Case] == "pass" {
				moved = true
				chans[d.Channel] = true
			}
		}
		if moved {
			res.Verdict = "caught"
			res.Cases = append(res.Cases, cs.Case)
		}
	}
	for ch := range chans {
		res.Channels = append(res.Channels, ch)
	}
	sort.Strings(res.Channels)
}

// ---- the generated tree

type tree struct{ dir string }

func (t *tree) path(rel string) string { return filepath.Join(t.dir, rel) }

func (t *tree) read(rel string) (string, error) {
	b, err := os.ReadFile(t.path(rel))
	return string(b), err
}

func (t *tree) write(rel, s string) error { return os.WriteFile(t.path(rel), []byte(s), 0o644) }

// file is the generated file of a class ("a/b/C" -> app/a_b__C.go).
func file(class string) string {
	i := strings.LastIndexByte(class, '/')
	return "app/" + strings.ReplaceAll(class[:i], "/", "_") + "__" + class[i+1:] + ".go"
}

const (
	pkgRepo = "org/springframework/samples/petclinic/repository/jdbc/"
	pkgSvc  = "org/springframework/samples/petclinic/service/"
	proxies = "app/jago_proxies.go"
)

// editFile applies f to the file's text and writes the result.
func (t *tree) editFile(rel string, f func(src string) (string, error)) error {
	src, err := t.read(rel)
	if err != nil {
		return err
	}
	out, err := f(src)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	return t.write(rel, out)
}

// region is the text of the function that starts with head, from head
// to the next top-level function: its byte range in src.
func region(src, head string) (int, int, error) {
	i := strings.Index(src, head)
	if i < 0 {
		return 0, 0, fmt.Errorf("no %q", head)
	}
	if strings.Index(src[i+1:], head) >= 0 {
		return 0, 0, fmt.Errorf("%q occurs twice", head)
	}
	end := len(src)
	if j := strings.Index(src[i:], "\nfunc "); j >= 0 {
		end = i + j + 1
	}
	return i, end, nil
}

func inRegion(src, head string, f func(r string) (string, error)) (string, error) {
	a, b, err := region(src, head)
	if err != nil {
		return "", err
	}
	r, err := f(src[a:b])
	if err != nil {
		return "", err
	}
	return src[:a] + r + src[b:], nil
}

func methodName(descriptor string) string {
	n, _, _ := strings.Cut(descriptor, "(")
	return n
}

func className(internal string) string { return internal[strings.LastIndexByte(internal, '/')+1:] }

var statusPattern = regexp.MustCompile(`int\(web\.HttpStatus\((\d+)\)\)`)

// ---- seeds

func allSeeds(p *plan) []seed {
	var out []seed
	for _, o := range p.Operations {
		if o.Lane != laneGo {
			continue
		}
		o := o
		slug := opSlug(o.Name)
		ctrl, method := file(o.Class), methodName(o.Method)
		head := "func (this *" + className(o.Class) + ") " + method + "("
		out = append(out,
			seed{name: "status-" + slug, kind: "wrong success status", ops: []string{o.Name}, want: "http", edit: func(t *tree) error {
				return t.editFile(ctrl, func(src string) (string, error) {
					return inRegion(src, head, func(r string) (string, error) {
						ms := statusPattern.FindAllStringSubmatchIndex(r, -1)
						for i := len(ms) - 1; i >= 0; i-- {
							code := r[ms[i][2]:ms[i][3]]
							if !strings.HasPrefix(code, "2") {
								continue
							}
							to := "200"
							if code == "200" {
								to = "202"
							}
							return r[:ms[i][2]] + to + r[ms[i][3]:], nil
						}
						return "", fmt.Errorf("%w: no success status in %s", errNotApplicable, method)
					})
				})
			}},
			seed{name: "missing-" + slug, kind: "wrong status on a missing id", ops: []string{o.Name}, want: "http", edit: func(t *tree) error {
				return t.editFile(ctrl, func(src string) (string, error) {
					return inRegion(src, head, func(r string) (string, error) {
						if !strings.Contains(r, "int(web.HttpStatus(404))") {
							return "", fmt.Errorf("%w: %s has no 404", errNotApplicable, method)
						}
						return strings.Replace(r, "int(web.HttpStatus(404))", "int(web.HttpStatus(400))", 1), nil
					})
				})
			}},
			seed{name: "validation-" + slug, kind: "dropped method validation (@Min on a parameter)", ops: []string{o.Name}, want: "http", edit: func(t *tree) error {
				// Every handler with a path variable, and the v2 pages, has a
				// constraint on a parameter; the others have none to drop.
				if !strings.Contains(o.Name, "{") && !strings.Contains(o.Name, "/v2/") {
					return fmt.Errorf("%w: %s has no constrained parameter", errNotApplicable, method)
				}
				return t.editFile("app/jago_web.go", func(src string) (string, error) {
					const guard = "\t\tif validation != nil {\n"
					if strings.Count(src, guard) != 1 {
						return "", fmt.Errorf("no single method validation guard in jago_web.go")
					}
					return strings.Replace(src, guard, "\t\tif validation != nil && !strings.HasSuffix(key, \".\"+"+strconv.Quote(method)+") {\n", 1), nil
				})
			}},
			seed{name: "role-" + slug, kind: "dropped role check", ops: []string{o.Name}, want: "http", edit: func(t *tree) error {
				return t.editFile(proxies, func(src string) (string, error) {
					if !strings.Contains(src, "func (this *"+className(o.Class)+") ") {
						return "", fmt.Errorf("%w: %s has no method proxy, its access is decided by the filter chain", errNotApplicable, className(o.Class))
					}
					return inRegion(src, "func (this *"+className(o.Class)+") "+method+"__proxy(", func(r string) (string, error) {
						a := strings.Index(r, "\tjagoRule")
						b := strings.Index(r, "\n\t})\n")
						if a < 0 || b < a {
							return "", fmt.Errorf("%w: %s has no role check", errNotApplicable, method)
						}
						return r[:a] + r[b+len("\n\t})\n"):], nil
					})
				})
			}},
			// A handler that redirects (the root): the target and the
			// context path in front of it are its whole behaviour.
			seed{name: "redirect-target-" + slug, kind: "redirect to another page", ops: []string{o.Name}, want: "http", edit: func(t *tree) error {
				return t.editFile(ctrl, func(src string) (string, error) {
					return inRegion(src, head, func(r string) (string, error) {
						if !strings.Contains(r, ".SendRedirect(") || strings.Count(r, "/swagger-ui/index.html") != 1 {
							return "", fmt.Errorf("%w: %s does not redirect to the swagger page", errNotApplicable, method)
						}
						return strings.Replace(r, "/swagger-ui/index.html", "/swagger-ui/index.htm", 1), nil
					})
				})
			}},
			seed{name: "redirect-context-" + slug, kind: "redirect loses the context path", ops: []string{o.Name}, want: "http", edit: func(t *tree) error {
				return t.editFile(ctrl, func(src string) (string, error) {
					return inRegion(src, head, func(r string) (string, error) {
						if !strings.Contains(r, ".SendRedirect(") || strings.Count(r, "this.servletContextPath, ") != 1 {
							return "", fmt.Errorf("%w: %s does not redirect under the context path", errNotApplicable, method)
						}
						return strings.Replace(r, "this.servletContextPath, ", `"", `, 1), nil
					})
				})
			}},
		)
	}
	out = append(out, repositorySeeds()...)
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

func repositorySeeds() []seed {
	var out []seed
	// An UPDATE that leaves its last column out.
	for _, u := range []struct{ repo, table, op string }{
		{"JdbcOwnerRepositoryImpl", "owners", "PUT /api/owners/{ownerId}"},
		{"JdbcPetRepositoryImpl", "pets", "PUT /api/pets/{petId}"},
		{"JdbcPetRepositoryImpl", "pets", "PUT /api/owners/{ownerId}/pets/{petId}"},
		{"JdbcVisitRepositoryImpl", "visits", "PUT /api/visits/{visitId}"},
	} {
		u := u
		pat := regexp.MustCompile(`("UPDATE ` + u.table + ` SET [^"]*?)(, \w+=:\w+)( WHERE)`)
		out = append(out, seed{name: "update-column-" + u.table + "-" + opSlug(u.op), kind: "statement changed (UPDATE loses a column)", ops: []string{u.op}, want: "sql", edit: func(t *tree) error {
			return t.editFile(file(pkgRepo+u.repo), func(src string) (string, error) {
				if !pat.MatchString(src) {
					return "", fmt.Errorf("%w: no UPDATE %s", errNotApplicable, u.table)
				}
				return pat.ReplaceAllString(src, "$1$3"), nil
			})
		}})
	}
	// The same for the two UPDATEs of a single column, which has no
	// column to drop: the value goes through a function.
	for _, u := range []struct{ repo, table, op string }{
		{"JdbcPetTypeRepositoryImpl", "types", "PUT /api/pettypes/{petTypeId}"},
		{"JdbcSpecialtyRepositoryImpl", "specialties", "PUT /api/specialties/{specialtyId}"},
	} {
		u := u
		out = append(out, seed{name: "update-value-" + u.table + "-" + opSlug(u.op), kind: "statement changed (UPDATE stores lower(name))", ops: []string{u.op}, want: "sql", edit: func(t *tree) error {
			return t.editFile(file(pkgRepo+u.repo), func(src string) (string, error) {
				old := `"UPDATE ` + u.table + ` SET name=:name WHERE`
				if strings.Count(src, old) != 1 {
					return "", fmt.Errorf("%w: no single-column UPDATE %s", errNotApplicable, u.table)
				}
				return strings.Replace(src, old, `"UPDATE `+u.table+` SET name=lower(:name) WHERE`, 1), nil
			})
		}})
	}
	// A bind that is not the request's value.
	for _, b := range []struct {
		repo, key, what string
		ops             []string
	}{
		{"JdbcPetRepositoryImpl", "name", "pet name", []string{"PUT /api/pets/{petId}", "POST /api/owners/{ownerId}/pets"}},
		{"JdbcVisitRepositoryImpl", "description", "visit description", []string{"POST /api/visits", "PUT /api/visits/{visitId}", "POST /api/owners/{ownerId}/pets/{petId}/visits"}},
		{"JdbcUserRepositoryImpl", "role", "user role", []string{"POST /api/users"}},
	} {
		b := b
		pat := regexp.MustCompile(`(a__\d+ := (?:java\.SAny\()?"` + b.key + `"\)?\n\t+a__\d+ := )[^\n]*\n`)
		out = append(out, seed{name: "bind-" + strings.ReplaceAll(b.what, " ", "-"), kind: "bind value replaced", ops: b.ops, want: "sql", edit: func(t *tree) error {
			return t.editFile(file(pkgRepo+b.repo), func(src string) (string, error) {
				if !pat.MatchString(src) {
					return "", fmt.Errorf("%w: no bind %q", errNotApplicable, b.key)
				}
				return pat.ReplaceAllString(src, "${1}java.SAny(\"seeded\")\n"), nil
			})
		}})
	}
	// Two statements in the other order.
	out = append(out,
		seed{name: "reorder-pet-delete", kind: "statements reordered (pet deleted before its visits)", ops: []string{"DELETE /api/pets/{petId}"}, want: "sql", edit: func(t *tree) error {
			return t.editFile(file(pkgRepo+"JdbcPetRepositoryImpl"), func(src string) (string, error) {
				return inRegion(src, "func (this *JdbcPetRepositoryImpl) delete(", func(r string) (string, error) {
					lines := strings.Split(r, "\n")
					closing := lastIndex(lines, "}")
					loop := firstWithPrefix(lines, "\tfor ")
					if closing < 2 || loop < 0 {
						return "", fmt.Errorf("%w: the shape of delete changed", errNotApplicable)
					}
					last := lines[closing-1]
					rest := append(append(append([]string{}, lines[:loop]...), last), lines[loop:closing-1]...)
					return strings.Join(append(rest, lines[closing:]...), "\n"), nil
				})
			})
		}},
		seed{name: "reorder-user-roles", kind: "statements reordered (roles inserted before the old ones are deleted)", ops: []string{"POST /api/users"}, want: "sql", edit: func(t *tree) error {
			return t.editFile(file(pkgRepo+"JdbcUserRepositoryImpl"), func(src string) (string, error) {
				return inRegion(src, "func (this *JdbcUserRepositoryImpl) updateUserRoles(", func(r string) (string, error) {
					lines := strings.Split(r, "\n")
					closing := lastIndex(lines, "}")
					loop := firstWithPrefix(lines, "\tfor ")
					del := firstWithPrefix(lines, "\t_ = java.NN(this.namedParameterJdbcTemplate")
					if closing < 2 || loop < 0 || del < 0 || del > loop {
						return "", fmt.Errorf("%w: the shape of updateUserRoles changed", errNotApplicable)
					}
					rest := append(append(append([]string{}, lines[:del]...), lines[loop:closing]...), lines[del:loop]...)
					return strings.Join(append(rest, lines[closing:]...), "\n"), nil
				})
			})
		}},
		seed{name: "reorder-pet-lookups", kind: "statements reordered (owners read before the types)", ops: []string{"GET /api/pets"}, want: "sql", edit: func(t *tree) error {
			return t.editFile(file(pkgRepo+"JdbcPetRepositoryImpl"), func(src string) (string, error) {
				a := strings.Index(src, "\tvar petTypes java.Collection = ")
				aEnd := strings.Index(src, "\t_ = petTypes\n")
				b := strings.Index(src, "\tvar owners java.Collection = ")
				bEnd := strings.Index(src, "\t_ = owners\n")
				if a < 0 || aEnd < a || b < aEnd || bEnd < b {
					return "", fmt.Errorf("%w: the shape of findAll changed", errNotApplicable)
				}
				aEnd += len("\t_ = petTypes\n")
				bEnd += len("\t_ = owners\n")
				return src[:a] + src[b:bEnd] + src[aEnd:b] + src[a:aEnd] + src[bEnd:], nil
			})
		}},
	)
	// A transaction that commits where Spring's rolls back.
	for _, tx := range []struct {
		method, service string
		ops             []string
	}{
		{"saveVisit", "ClinicServiceImpl", []string{"POST /api/visits", "POST /api/owners/{ownerId}/pets/{petId}/visits"}},
		{"savePet", "ClinicServiceImpl", []string{"POST /api/owners/{ownerId}/pets", "PUT /api/pets/{petId}"}},
		{"saveOwner", "ClinicServiceImpl", []string{"POST /api/owners", "PUT /api/owners/{ownerId}"}},
		{"savePetType", "ClinicServiceImpl", []string{"POST /api/pettypes", "PUT /api/pettypes/{petTypeId}"}},
		{"saveSpecialty", "ClinicServiceImpl", []string{"POST /api/specialties", "PUT /api/specialties/{specialtyId}"}},
		{"saveUser", "UserServiceImpl", []string{"POST /api/users"}},
	} {
		tx := tx
		out = append(out, seed{name: "commit-on-failure-" + tx.method, kind: "commits on a failing request", ops: tx.ops, want: "tx", edit: func(t *tree) error {
			return t.editFile(proxies, func(src string) (string, error) {
				old := `Method: "org.springframework.samples.petclinic.service.` + tx.service + `.` + tx.method + `"`
				if strings.Count(src, old) != 1 {
					return "", fmt.Errorf("%w: no transaction attributes for %s", errNotApplicable, tx.method)
				}
				return strings.Replace(src, old, old+`, NoRollbackFor: []string{"java.lang.Throwable"}`, 1), nil
			})
		}})
	}
	return out
}

func opSlug(label string) string {
	s := strings.NewReplacer(" ", "-", "/", "-", "{", "", "}", "").Replace(strings.ToLower(label))
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}

func lastIndex(lines []string, s string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i] == s {
			return i
		}
	}
	return -1
}

func firstWithPrefix(lines []string, prefix string) int {
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	return -1
}
