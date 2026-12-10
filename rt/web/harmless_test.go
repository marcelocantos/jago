// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"os"
	"sort"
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
var notSettable = map[string]string{
	"server.port":    "the driver passes --server.port, which outranks a profile's file",
	"server.address": "the driver passes --server.address, which outranks a profile's file",
}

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

// harmlessProperties are the names a Boot line classes harmless, in
// order, with the values to set them to.
func harmlessProperties(line string) (names []string, values map[string]string) {
	values = map[string]string{}
	for name, m := range bindable[line] {
		if c, _ := classify(line, name); c != classHarmless {
			continue
		}
		if _, skip := notSettable[name]; skip {
			continue
		}
		names = append(names, name)
		values[name] = harmlessValue(name, m)
	}
	sort.Strings(names)
	return names, values
}

// harmlessProfile is the profile that sets them: harmless-3 for Boot 3,
// harmless-4 for Boot 4 (a name is harmless on one line and honoured on
// the other, server.error.* for one).
func harmlessProfile(line string) (profile, file, text string) {
	major := line[:1]
	profile = "harmless-" + major
	file = "testdata/recorder/src/main/resources/application-" + profile + ".properties"
	names, values := harmlessProperties(line)
	var b strings.Builder
	b.WriteString("# GENERATED by TestHarmlessProfileIsGenerated (JAGO_GENERATE=1): every property\n")
	b.WriteString("# rt/web classes harmless on Boot " + line + ", set to a value that is not its\n")
	b.WriteString("# default. Real Spring must answer every request as it does without them.\n")
	b.WriteString("# only-boot=" + major + "\n")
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

func TestHarmlessProfileIsGenerated(t *testing.T) {
	for _, line := range lines {
		_, file, want := harmlessProfile(line)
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
