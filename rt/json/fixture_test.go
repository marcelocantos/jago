// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"encoding/base64"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// The fixtures under testdata/fixtures were recorded from real Jackson
// behind Spring's JSON converter (see README.md). Each case is an input
// read as a type and, when that succeeds, written back. The tests build
// the descriptors from the witness dump recorded alongside and replay
// every case.

type outcome struct {
	OK           bool    `json:"ok"`
	Text         string  `json:"text"`
	Exception    string  `json:"exception"`
	Message      string  `json:"message"`
	Cause        *string `json:"cause"`
	CauseMessage *string `json:"causeMessage"`
}

type fixtureCase struct {
	ID         string   `json:"id"`
	Type       string   `json:"type"`
	JSON       *string  `json:"json"`
	JSONBase64 *string  `json:"jsonBase64"`
	Read       outcome  `json:"read"`
	Write      *outcome `json:"write"`
}

func (c *fixtureCase) input(t *testing.T) []byte {
	if c.JSON != nil {
		return []byte(*c.JSON)
	}
	b, err := base64.StdEncoding.DecodeString(*c.JSONBase64)
	if err != nil {
		t.Fatalf("%s: %v", c.ID, err)
	}
	return b
}

type fixtureFile struct {
	Recorded map[string]string `json:"recorded"`
	Cases    []fixtureCase     `json:"cases"`
}

func fixtureDirs(t *testing.T) []string {
	dirs, err := filepath.Glob("testdata/fixtures/boot-*/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(dirs)
	return dirs
}

const (
	notReadable  = "org.springframework.http.converter.HttpMessageNotReadableException"
	notConverted = "org.springframework.http.converter.HttpMessageConversionException"
)

// refusedProfiles are the recorded profiles whose mapper configuration
// this pack refuses, by name (README.md, "What fails loudly"): what real
// Jackson did is recorded, the pack must stop with the setting's name.
var refusedProfiles = map[string]string{
	// spring.jackson.serialization.write-dates-with-zone-id=true
	"jackson-zone": "SerializationFeature.WRITE_DATES_WITH_ZONE_ID",
	// The single-property profiles (rt/web properties.go): a setting whose
	// effect is recorded, and which the mapper's own configuration check
	// refuses by name where the pack does not implement it.
	"boot-3.5/jp-parser":   "JsonParser.Feature.ALLOW_SINGLE_QUOTES",
	"boot-4.0/jp-enum":     "EnumFeature.WRITE_ENUMS_TO_LOWERCASE",
	"boot-4.0/jp-jackson2": "MapperFeature.DETECT_PARAMETER_NAMES",
}

// typesRefusedUnder are the profiles under which the pack builds the
// mapper and refuses, by name, the types the setting changes the meaning
// of: each case of such a type is answered as refused, with this text.
var typesRefusedUnder = map[string]string{
	"jp-leniency":   "@JsonFormat with features or leniency",
	"jp-visibility": "no accessor field:",
}

// TestFixtures replays every recorded case under every recorded profile.
func TestFixtures(t *testing.T) {
	for _, dir := range fixtureDirs(t) {
		profile := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		t.Run(profile, func(t *testing.T) {
			dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
			if err != nil {
				t.Fatal(err)
			}
			built, err := witness.Build(dump, jsontest.JDK(), recorder.Accessors())
			if err == nil {
				_, err = json.NewMapper(built.Config)
			}
			want, ok := refusedProfiles[filepath.Base(dir)]
			if !ok {
				want, ok = refusedProfiles[filepath.Base(filepath.Dir(dir))+"/"+filepath.Base(dir)]
			}
			if ok {
				// The mapper configuration is one the pack refuses, by name.
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("this profile's mapper must be refused naming %q: got %v", want, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("the mapper configuration of this profile is refused: %v", err)
			}
			mapper, err := json.NewMapper(built.Config)
			if err != nil {
				t.Fatal(err)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
			total, refused := 0, 0
			gaps := &messageGaps{refusal: typesRefusedUnder[filepath.Base(dir)], line: filepath.Base(filepath.Dir(dir)), profile: filepath.Base(dir), jackson3: built.Config.Jackson == 3, found: map[string]bool{}}
			for _, file := range files {
				if filepath.Base(file) == "witness-json.json" {
					continue
				}
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var f fixtureFile
				if err := stdjson.Unmarshal(data, &f); err != nil {
					t.Fatalf("%s: %v", file, err)
				}
				for i := range f.Cases {
					c := &f.Cases[i]
					total++
					if replay(t, mapper, built, c, gaps) {
						refused++
					}
				}
			}
			gaps.check(t)
			t.Logf("%d cases, of which %d are of types the pack refuses by name and %d fail with a message this pack words as Jackson 2 does",
				total, refused, len(gaps.found))
		})
	}
}

// replay runs one case and reports whether its type is refused.
func replay(t *testing.T, mapper *json.Mapper, built *witness.Built, c *fixtureCase, gaps *messageGaps) (refused bool) {
	typ := built.Types[c.Type]
	if typ == nil {
		t.Errorf("%s: type %s is not in the witness dump", c.ID, c.Type)
		return false
	}
	in := c.input(t)
	fail := func(format string, args ...any) {
		t.Helper()
		t.Errorf("%s: %s as %s\n  %s", c.ID, in, c.Type, fmt.Sprintf(format, args...))
	}
	v, err := mapper.Read(typ, in)
	var unsupported *witness.Unsupported
	if errors.As(err, &unsupported) {
		// On Jackson 3 a map keyed by an enum is an EnumMap, which this
		// pack does not build: such types are refused there.
		enumMap := gaps.jackson3 && strings.Contains(err.Error(), "EnumMapDeserializer")
		byProfile := gaps.refusal != "" && strings.Contains(err.Error(), gaps.refusal)
		if !strings.HasPrefix(c.Type, "recorder.json.Unsupported$") && !enumMap && !byProfile {
			fail("refused: %v", err)
		}
		return true
	}
	if errors.Is(err, json.ErrEncoding) || errors.Is(err, json.ErrInvalidMemberName) || errors.Is(err, json.ErrCreatorFallback) || errors.Is(err, json.ErrExtendedYear) {
		// Declared residue: Jackson detects UTF-16 and UTF-32; this pack refuses them.
		return true
	}
	var jerr *json.Error
	switch {
	case err != nil && !errors.As(err, &jerr):
		fail("unexpected error: %v", err)
		return false
	case err != nil && c.Read.OK:
		fail("Jackson reads this; got %s: %s", jerr.Class, jerr.Error())
		return false
	case err == nil && !c.Read.OK:
		fail("Jackson rejects this (%s); it was read", deref(c.Read.CauseMessage))
		return false
	case err != nil:
		wantSpring := notReadable
		if jerr.Definition() {
			wantSpring = notConverted
		}
		if c.Read.Exception != wantSpring {
			fail("Spring raises %s; this maps to %s", c.Read.Exception, wantSpring)
		}
		// The wording: Jackson's class and message, and Spring's message
		// built from it. On the Jackson 3 line these are compared against
		// a committed list of the cases known to differ.
		wording := fail
		if gaps.jackson3 {
			differs := false
			wording = func(string, ...any) { differs = true }
			defer func() {
				if differs {
					gaps.found[c.ID] = true
				}
			}()
		}
		if c.Read.Cause != nil && jackson2Exception(*c.Read.Cause) != jerr.Class {
			wording("exception class\n   got %s\n  want %s", jerr.Class, *c.Read.Cause)
		}
		if !jerr.Definition() {
			if got := envelopeText("JSON parse error: " + jerr.Original); got != c.Read.Message {
				wording("Spring's message\n   got %q\n  want %q", got, c.Read.Message)
			}
		}
		if c.Read.CauseMessage != nil && envelopeText(jerr.Error()) != *c.Read.CauseMessage {
			wording("Jackson's message\n   got %q\n  want %q", jerr.Error(), *c.Read.CauseMessage)
		}
		return false
	}
	if c.Write == nil {
		return false
	}
	if !c.Write.OK {
		// The recorder asks the converter to write whatever was read; for a
		// null root Spring never calls the converter, so nothing was recorded.
		if v == nil {
			return false
		}
		if _, werr := mapper.Write(typ, v); werr == nil {
			fail("Jackson fails to write this value (%s); it was written", c.Write.Message)
		}
		return false
	}
	out, werr := mapper.Write(typ, v)
	if werr != nil {
		if errors.As(werr, &unsupported) && strings.HasPrefix(c.Type, "recorder.json.Unsupported$") {
			return true
		}
		fail("write failed: %v", werr)
		return false
	}
	if string(out) != c.Write.Text {
		fail("written text\n   got %s\n  want %s", out, c.Write.Text)
	}
	return false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// jackson2Exception names a Jackson 3 exception class as Jackson 2
// names it: json.Error.Class is the Jackson 2 vocabulary on both lines.
func jackson2Exception(class string) string {
	switch class {
	case "tools.jackson.core.exc.StreamReadException":
		return json.ClassParse
	case "tools.jackson.core.exc.UnexpectedEndOfInputException":
		return json.ClassEOF
	case "tools.jackson.databind.DatabindException":
		return json.ClassMapping
	}
	if rest, ok := strings.CutPrefix(class, "tools.jackson."); ok {
		return "com.fasterxml.jackson." + rest
	}
	return class
}

// messageGaps holds the cases of one profile whose failure this pack
// words differently from the recording. Jackson 3 reworded many of its
// messages; rt/json words them as Jackson 2 does. What is accepted,
// what is rejected and what is written are compared on both lines;
// the wording on Jackson 3 is a declared gap, kept as a ratchet in
// testdata/jackson3-wording.txt: a case that starts to differ, or stops
// differing, fails the test until the list is changed on purpose
// (JAGO_UPDATE_WORDING=1 rewrites it).
type messageGaps struct {
	// refusal is the text of the refusal by name that a profile's
	// setting makes of the types it changes the meaning of.
	refusal       string
	line, profile string
	jackson3      bool
	found         map[string]bool
}

const wordingFile = "testdata/jackson3-wording.txt"

func (g *messageGaps) key(id string) string { return g.line + "/" + g.profile + " " + id }

var wordingUpdates = map[string][]string{}

func (g *messageGaps) check(t *testing.T) {
	if !g.jackson3 {
		return
	}
	var found []string
	for id := range g.found {
		found = append(found, g.key(id))
	}
	sort.Strings(found)
	if os.Getenv("JAGO_UPDATE_WORDING") != "" {
		wordingUpdates[g.line+"/"+g.profile] = found
		return
	}
	known := map[string]bool{}
	data, _ := os.ReadFile(wordingFile)
	prefix := g.line + "/" + g.profile + " "
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, prefix) {
			known[line] = true
		}
	}
	for _, k := range found {
		if !known[k] {
			t.Errorf("%s: the wording differs from Jackson 3's and the case is not in %s", k, wordingFile)
		}
		delete(known, k)
	}
	for k := range known {
		t.Errorf("%s: listed in %s, but the wording now agrees: remove it from the list", k, wordingFile)
	}
}

// TestMain writes the wording list when asked to.
func TestMain(m *testing.M) {
	code := m.Run()
	if os.Getenv("JAGO_UPDATE_WORDING") != "" && len(wordingUpdates) > 0 {
		var all []string
		for _, lines := range wordingUpdates {
			all = append(all, lines...)
		}
		sort.Strings(all)
		head := "# Cases recorded on the Jackson 3 line whose failure rt/json words as Jackson 2 does\n" +
			"# (the exception class or the message text differs; that the input is rejected agrees).\n" +
			"# Maintained by: JAGO_UPDATE_WORDING=1 go test ./rt/json/ -run TestFixtures\n"
		if err := os.WriteFile(wordingFile, []byte(head+strings.Join(all, "\n")+"\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
	}
	os.Exit(code)
}

// envelopeText is a message as the recorder's envelope carries it: the
// recorder writes a failure's message with a plain ObjectMapper into the
// fixture, and a lone surrogate (which a Go string holds as its three
// WTF-8 bytes) arrives there as "?".
func envelopeText(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2] >= 0x80 && s[i+2] <= 0xBF {
			out = append(out, '?')
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}
