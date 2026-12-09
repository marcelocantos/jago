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
			if err != nil {
				t.Fatalf("the mapper configuration of this profile is refused: %v", err)
			}
			mapper, err := json.NewMapper(built.Config)
			if err != nil {
				t.Fatalf("the mapper configuration of this profile is refused: %v", err)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
			total, refused := 0, 0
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
					if replay(t, mapper, built, c) {
						refused++
					}
				}
			}
			t.Logf("%d cases, of which %d are of types the pack refuses by name", total, refused)
		})
	}
}

// replay runs one case and reports whether its type is refused.
func replay(t *testing.T, mapper *json.Mapper, built *witness.Built, c *fixtureCase) (refused bool) {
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
		if !strings.HasPrefix(c.Type, "recorder.json.Unsupported$") {
			fail("refused: %v", err)
		}
		return true
	}
	if errors.Is(err, json.ErrEncoding) {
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
		if c.Read.Cause != nil && *c.Read.Cause != jerr.Class {
			fail("exception class\n   got %s\n  want %s", jerr.Class, *c.Read.Cause)
		}
		if !jerr.Definition() {
			if got := "JSON parse error: " + jerr.Original; got != c.Read.Message {
				fail("Spring's message\n   got %q\n  want %q", got, c.Read.Message)
			}
		}
		if c.Read.CauseMessage != nil && jerr.Error() != *c.Read.CauseMessage {
			fail("Jackson's message\n   got %q\n  want %q", jerr.Error(), *c.Read.CauseMessage)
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
