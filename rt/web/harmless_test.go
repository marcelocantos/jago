// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The falsification of "harmless": the recorder's harmless profile sets
// every property this pack classes harmless, on either line, to a value
// that is not its default, and every request list that is recorded under
// the default profile is recorded under it too. A property that did
// change an answer would show as a difference between the two
// recordings (TestHarmlessPropertiesChangeNothing). The profile's file
// is generated from the property table (JAGO_GENERATE=1 go test -run
// TestHarmlessProfileIsGenerated), so that a property classed harmless
// later is in it.

// notSettable are harmless properties a profile file cannot falsify, with
// the reason.
var notSettable = map[string]string{}

// harmlessValues are the values of harmless properties whose type does
// not say what is valid.
var harmlessValues = map[string]string{
	"server.tomcat.threads.max":                    "250",
	"server.tomcat.threads.min-spare":              "11",
	"server.tomcat.max-connections":                "8193",
	"server.tomcat.accept-count":                   "101",
	"server.tomcat.processor-cache":                "201",
	"server.tomcat.basedir":                        "${java.io.tmpdir}/jago-harmless-tomcat",
	"server.tomcat.accesslog.directory":            "${java.io.tmpdir}/jago-harmless-logs",
	"server.tomcat.accesslog.pattern":              "combined",
	"server.tomcat.accesslog.prefix":               "jago_access",
	"server.tomcat.accesslog.suffix":               ".txt",
	"server.tomcat.accesslog.encoding":             "UTF-8",
	"server.tomcat.accesslog.locale":               "en",
	"server.tomcat.accesslog.file-date-format":     ".yyyy",
	"server.tomcat.accesslog.condition-if":         "jago-if",
	"server.tomcat.accesslog.condition-unless":     "jago-unless",
	"server.tomcat.use-apr":                        "when-available",
	"server.tomcat.background-processor-delay":     "11s",
	"server.shutdown":                              "immediate",
	"server.servlet.application-display-name":      "jago-harmless",
	"server.servlet.jsp.class-name":                "org.apache.jasper.servlet.JspServlet",
	"server.servlet.jsp.init-parameters":           "",
	"spring.mandatory-file-encoding":               "UTF-8",
	"spring.http.client.factory":                   "simple",
	"spring.http.client.redirects":                 "dont-follow",
	"spring.http.reactiveclient.redirects":         "dont-follow",
	"spring.http.reactiveclient.connector":         "jdk",
	"spring.http.client.ssl.bundle":                "",
	"spring.http.reactiveclient.ssl.bundle":        "",
	"spring.mvc.locale":                            "fr",
	"spring.mvc.locale-resolver":                   "fixed",
	"spring.mvc.format.date":                       "yyyy-MM-dd",
	"spring.mvc.format.date-time":                  "yyyy-MM-dd HH:mm:ss",
	"spring.mvc.format.time":                       "HH:mm:ss",
	"spring.mvc.view.prefix":                       "/jago/",
	"spring.mvc.view.suffix":                       ".jago",
	"spring.mvc.async.request-timeout":             "7s",
	"spring.servlet.multipart.location":            "${java.io.tmpdir}/jago-harmless-multipart",
	"spring.servlet.multipart.max-file-size":       "3MB",
	"spring.servlet.multipart.max-request-size":    "30MB",
	"spring.servlet.multipart.file-size-threshold": "1KB",
	"spring.http.codecs.max-in-memory-size":        "1MB",
	"spring.jackson.joda-date-time-format":         "yyyy",
}

// harmlessValue is a value for a harmless property that is not its
// default and is valid for its type.
func harmlessValue(name string, m bindableProperty) string {
	if v, ok := harmlessValues[name]; ok {
		return v
	}
	if m.deprecation == "error" {
		return "jago-removed"
	}
	switch {
	case strings.HasSuffix(m.typ, "Boolean") || m.typ == "boolean":
		if strings.EqualFold(m.def, "true") {
			return "false"
		}
		return "true"
	case m.typ == "java.time.Duration":
		return "7s"
	case m.typ == "java.lang.Integer" || m.typ == "int":
		if m.def == "7" {
			return "8"
		}
		return "7"
	case m.typ == "org.springframework.util.unit.DataSize":
		return "3MB"
	case m.typ == "java.lang.String[]" || strings.HasPrefix(m.typ, "java.util.List<"):
		return "jago-a,jago-b"
	case m.typ == "java.nio.charset.Charset":
		return "UTF-8"
	case m.typ == "java.lang.String":
		return "jago-value"
	}
	return "jago-value"
}

// harmlessRounds is how many rounds of values the falsification takes
// after the first (harmless-3, harmless-4): round r sets every harmless
// property to the r-th of the values its type allows (below), and the last
// value again for a property that has fewer.
const harmlessRounds = 6

// enumConstants reads the constants of the enum types of a Boot line's
// properties (testdata/configmeta/EnumDump.java, from the jars).
func enumConstants(t testing.TB, line string) map[string][]string {
	data, err := os.ReadFile("testdata/configmeta/enums-" + line + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Enums map[string][]string `json:"enums"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Enums
}

// pathLike are the harmless properties that name a place on disk; they are
// set to the same scratch path every round, not to arbitrary text.
func pathLike(name string) bool {
	return strings.Contains(name, "basedir") || strings.Contains(name, "directory") || strings.HasSuffix(name, ".location")
}

// harmlessValueSet is every value the falsification sets a harmless
// property to, in order: each constant of an enum, true and false for a
// boolean, a typical and an extreme few for a duration, a size, a number, a
// charset, a locale, a list; the round r takes the r-th. A value the
// binder cannot convert is not among them: it stops Spring Boot itself,
// with or without this pack.
func harmlessValueSet(name string, m bindableProperty, enums map[string][]string) []string {
	if m.deprecation == "error" {
		return []string{"jago-removed"}
	}
	if v, ok := harmlessValues[name]; ok && pathLike(name) {
		return []string{v}
	}
	if constants, ok := enums[m.typ]; ok {
		return constants
	}
	var set []string
	switch {
	case strings.HasSuffix(m.typ, "Boolean") || m.typ == "boolean":
		set = []string{"true", "false"}
	case m.typ == "java.time.Duration":
		set = []string{"0s", "1s", "7s", "1h", "1d", "7d"}
	case m.typ == "org.springframework.util.unit.DataSize":
		set = []string{"0B", "1B", "3MB", "10KB", "100MB", "1GB"}
	case m.typ == "java.lang.Integer" || m.typ == "int" || m.typ == "java.lang.Long" || m.typ == "long":
		set = []string{"0", "1", "7", "100", "1000", "100000"}
	case m.typ == "java.nio.charset.Charset":
		set = []string{"UTF-8", "US-ASCII", "ISO-8859-1", "UTF-16", "UTF-16LE", "UTF-32"}
	case m.typ == "java.util.Locale":
		set = []string{"en", "fr", "en_US", "de_DE", "zh_CN", "ja"}
	case m.typ == "java.lang.String[]" || strings.HasPrefix(m.typ, "java.util.List<"):
		set = []string{"jago-a", "jago-a,jago-b", "jago-a,jago-b,jago-c", "a b", "x", "y"}
	default:
		// Free text: what it means is not in the metadata ("x" is no
		// charset, no locale, no class name), so the typical value and
		// the default are tried, not arbitrary text.
		set = []string{harmlessValue(name, m)}
		if m.def != "" && m.def != set[0] {
			set = append(set, m.def)
		}
	}
	return set
}

// harmlessProperties are the names a Boot line classes harmless, in
// order, with the values to set them to in a round (0 is the first
// profile's values).
func harmlessProperties(t testing.TB, line string, round int) (names []string, values map[string]string) {
	values = map[string]string{}
	enums := enumConstants(t, line)
	for name, m := range bindable[line] {
		if c, _ := classify(line, name); c != classHarmless {
			continue
		}
		if _, skip := notSettable[name]; skip {
			continue
		}
		names = append(names, name)
		if round == 0 {
			values[name] = harmlessValue(name, m)
			continue
		}
		set := harmlessValueSet(name, m, enums)
		i := round - 1
		if i >= len(set) {
			i = len(set) - 1
		}
		values[name] = set[i]
	}
	sort.Strings(names)
	return names, values
}

// harmlessName is the profile of a line: harmless-3 for Boot 3.5, harmless-4
// for 4.0, harmless-41 and harmless-42 (a name is harmless on one line and
// honoured on another, server.error.* for one, partitioned for another);
// harmless-3-r1 and on for the rounds.
func harmlessName(line string) string {
	if line == "3.5" {
		return "harmless-3"
	}
	if line == "4.0" {
		return "harmless-4"
	}
	return "harmless-" + strings.ReplaceAll(line, ".", "")
}

// harmlessProfile is the profile that sets them.
func harmlessProfile(t testing.TB, line string, round int) (profile, file, text string) {
	profile = harmlessName(line)
	marker := line[:1]
	if line != "3.5" {
		marker = line // only that line: its harmless set is its own
	}
	if round > 0 {
		profile += "-r" + strconv.Itoa(round)
	}
	file = "testdata/recorder/src/main/resources/application-" + profile + ".properties"
	names, values := harmlessProperties(t, line, round)
	var b strings.Builder
	b.WriteString("# GENERATED by TestHarmlessProfileIsGenerated (JAGO_GENERATE=1): every property\n")
	b.WriteString("# rt/web classes harmless on Boot " + line + ", set to a value that is not its\n")
	b.WriteString("# default (round " + strconv.Itoa(round) + "). Real Spring must answer every request as it does without them.\n")
	b.WriteString("# only-boot=" + marker + "\n")
	for _, n := range names {
		if values[n] == "" {
			continue
		}
		fmt.Fprintf(&b, "%s=%s\n", n, values[n])
	}
	// Properties with a map or list value that a plain "name=value" line cannot give.
	if _, ok := bindable[line]["server.servlet.jsp.init-parameters"]; ok {
		b.WriteString("server.servlet.jsp.init-parameters.jago=value\n")
	}
	if _, ok := bindable[line]["spring.http.encoding.mapping"]; ok {
		b.WriteString("spring.http.encoding.mapping.fr=UTF-8\n")
	}
	return profile, file, b.String()
}

// harmlessLines are the Boot lines the harmless rounds are recorded on.
var harmlessLines = []string{"3.5", "4.0", "4.1", "4.2"}

func TestHarmlessProfileIsGenerated(t *testing.T) {
	for _, line := range harmlessLines {
		for round := 0; round <= harmlessRounds; round++ {
			_, file, want := harmlessProfile(t, line, round)
			if os.Getenv("JAGO_GENERATE") != "" {
				if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			got, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("%s is not what the property table makes of it: run JAGO_GENERATE=1 go test -run TestHarmlessProfileIsGenerated", file)
			}
		}
	}
}
