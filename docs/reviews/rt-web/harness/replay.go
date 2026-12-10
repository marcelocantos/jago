package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/docs/reviews/rt-web/fixture"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

func cmdReplay(argv []string) error {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	root := fs.String("root", reviewRoot(), "review directory")
	line := fs.String("line", "", "boot-3.5 or boot-4.0; empty replays both")
	outDir := fs.String("out", "", "results directory (default <root>/results)")
	fs.Parse(argv)
	out := *outDir
	if out == "" {
		out = filepath.Join(*root, "results")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	dirs, err := filepath.Glob(filepath.Join(*root, "fixtures", "boot-*", "*"))
	if err != nil {
		return err
	}
	sort.Strings(dirs)
	var failed []string
	for _, dir := range dirs {
		bootLine := filepath.Base(filepath.Dir(dir))
		if *line != "" && bootLine != *line {
			continue
		}
		res, err := replayDir(dir, bootLine)
		if err != nil {
			failed = append(failed, bootLine+"/"+filepath.Base(dir)+": "+err.Error())
			continue
		}
		name := bootLine + "-" + filepath.Base(dir) + ".json"
		if err := writeJSON(filepath.Join(out, name), res); err != nil {
			return err
		}
		fmt.Printf("%s/%s: %d exchanges, %d disagree, %d named refusals, %d send errors\n",
			bootLine, filepath.Base(dir), res.Total, len(res.Disagree), len(res.Refused), len(res.SendErrors))
	}
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "\n"))
	}
	return nil
}

type disagree struct {
	ID            string              `json:"id"`
	Method        string              `json:"method"`
	Path          string              `json:"path"`
	ReqHeaders    [][2]string         `json:"requestHeaders,omitempty"`
	Severity      string              `json:"severity"`
	SpringStatus  int                 `json:"springStatus"`
	GoStatus      int                 `json:"goStatus"`
	SpringHeaders map[string][]string `json:"springHeaders,omitempty"`
	GoHeaders     map[string][]string `json:"goHeaders,omitempty"`
	SpringBody    string              `json:"springBody"`
	GoBody        string              `json:"goBody"`
	Diffs         []string            `json:"diffs"`
	WordingOnly   bool                `json:"wordingOnly,omitempty"`
}

type namedRefusal struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Status int    `json:"status"`
	Reason string `json:"reason"`
	Body   string `json:"body"`
}

type replayResult struct {
	Profile    string         `json:"profile"`
	Boot       string         `json:"boot"`
	Total      int            `json:"total"`
	BuildNotes []string       `json:"buildNotes,omitempty"`
	BuildError string         `json:"buildError,omitempty"`
	Refused    []namedRefusal `json:"refused,omitempty"`
	Disagree   []disagree     `json:"disagree,omitempty"`
	SendErrors []string       `json:"sendErrors,omitempty"`
	Skipped    []string       `json:"skipped,omitempty"`
}

func replayDir(dir, bootLine string) (*replayResult, error) {
	profile := filepath.Base(dir)
	boot := "3.5"
	if strings.Contains(bootLine, "4.") || strings.HasSuffix(bootLine, "4.0") {
		boot = "4.0"
	}
	res := &replayResult{Profile: bootLine + "/" + profile, Boot: boot}
	app, err := buildProfile(dir, boot)
	if err != nil {
		res.BuildError = err.Error()
		if strings.Contains(err.Error(), "not implemented") {
			res.Refused = append(res.Refused, namedRefusal{
				ID: "build", Method: profile, Reason: err.Error(),
			})
		}
		return res, nil
	}
	res.BuildNotes = app.notes
	for k, e := range app.refused {
		res.Refused = append(res.Refused, namedRefusal{ID: "register:" + k, Reason: e.Error()})
	}
	sort.Slice(res.Refused, func(i, j int) bool { return res.Refused[i].ID < res.Refused[j].ID })

	server := httptest.NewServer(app.app)
	defer server.Close()
	addr := strings.TrimPrefix(server.URL, "http://")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	jackson3 := strings.HasPrefix(boot, "4.")
	for _, file := range files {
		base := filepath.Base(file)
		if strings.HasPrefix(base, "witness-") {
			continue
		}
		f, err := fixture.Load(file)
		if err != nil {
			return nil, err
		}
		for i := range f.Exchange {
			e := &f.Exchange[i]
			if strings.Contains(e.Request.Path, "/rv/json/cycle") {
				res.Skipped = append(res.Skipped, e.Request.ID+" cycle (run separately)")
				continue
			}
			res.Total++
			got, err := fixture.Send(addr, &e.Request)
			if err != nil {
				res.SendErrors = append(res.SendErrors, e.Request.ID+" "+e.Request.Method+" "+e.Request.Path+": "+err.Error())
				continue
			}
			if method := got.Headers[web.NotConvertedHeader]; len(method) > 0 {
				reason := strings.TrimSpace(string(got.Body))
				if err := app.refused[webtest.Key(method[0])]; err != nil {
					reason = err.Error()
				}
				res.Refused = append(res.Refused, namedRefusal{
					ID: e.Request.ID, Method: e.Request.Method, Path: e.Request.Path,
					Status: got.Status, Reason: reason, Body: clip(got.Body, 500),
				})
				if got.Status == e.Response.Status && bodiesMatchStatus(e, got) {
					continue
				}
				// A 501 where Spring answered something else is a refusal,
				// recorded above, not a silent mismatch.
				continue
			}
			d := diffExchange(e, got, jackson3)
			if d != nil {
				res.Disagree = append(res.Disagree, *d)
			}
		}
	}
	sort.SliceStable(res.Disagree, func(i, j int) bool {
		return severityRank(res.Disagree[i].Severity) < severityRank(res.Disagree[j].Severity)
	})
	return res, nil
}

func bodiesMatchStatus(e *fixture.Exchange, got *fixture.Response) bool {
	return got.Status == e.Response.Status
}

func diffExchange(e *fixture.Exchange, got *fixture.Response, jackson3 bool) *disagree {
	var diffs []string
	statusDiff := got.Status != e.Response.Status
	if statusDiff {
		diffs = append(diffs, fmt.Sprintf("status: want %d, got %d", e.Response.Status, got.Status))
	}
	diffs = append(diffs, compareHeaders(e.Response.Headers, got.Headers)...)
	equal, wording := bodiesEqual(e.Response.Body, got.Body, e.Response.Headers, jackson3)
	if !equal {
		diffs = append(diffs, "body")
	}
	if len(diffs) == 0 {
		return nil
	}
	// A Jackson 3 message-only gap, same status and same other headers,
	// is labelled rather than treated as a silent behavioural miss.
	headerDiffs := 0
	ctDiff := false
	for _, d := range diffs {
		if strings.HasPrefix(d, "header ") {
			headerDiffs++
			if strings.HasPrefix(d, "header Content-Type") {
				ctDiff = true
			}
		}
	}
	sev := "header"
	switch {
	case statusDiff:
		sev = "status"
	case ctDiff:
		sev = "content-type"
	case !equal:
		sev = "body"
	}
	if wording && !statusDiff && headerDiffs == 0 {
		sev = "jackson3-wording"
	}
	return &disagree{
		ID: e.Request.ID, Method: e.Request.Method, Path: e.Request.Path,
		ReqHeaders: e.Request.Headers, Severity: sev,
		SpringStatus: e.Response.Status, GoStatus: got.Status,
		SpringHeaders: e.Response.Headers, GoHeaders: got.Headers,
		SpringBody: clip(e.Response.Body, 1500), GoBody: clip(got.Body, 1500),
		Diffs: diffs, WordingOnly: wording && !statusDiff && headerDiffs == 0 && !equal,
	}
}

func severityRank(s string) int {
	switch s {
	case "status":
		return 0
	case "content-type":
		return 1
	case "body":
		return 2
	case "header":
		return 3
	case "jackson3-wording":
		return 4
	}
	return 5
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
