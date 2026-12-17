// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/web/internal/fixture"
)

var lines = []string{"3.5", "4.0", "4.1", "4.2"}

func bootOf(line string) string { return line }

// TestConfigTableIsGenerated: properties_table.go is what
// internal/genconfig makes of the extraction committed under
// testdata/configmeta, which is the spring-configuration-metadata.json
// of the Boot jars of each recorder build.
func TestConfigTableIsGenerated(t *testing.T) {
	for _, line := range lines {
		data, err := os.ReadFile("testdata/configmeta/boot-" + line + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Boot       string
			Properties []struct {
				Name        string
				Type        string
				Default     any `json:"defaultValue"`
				Deprecation string
			}
		}
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		if f.Boot != line || len(f.Properties) == 0 {
			t.Fatalf("%s: %+v", line, f.Boot)
		}
		if len(f.Properties) != len(bindable[line]) {
			t.Errorf("Boot %s: the extraction has %d properties, the table %d (run go run ./internal/genconfig)", line, len(f.Properties), len(bindable[line]))
		}
		for _, p := range f.Properties {
			got, ok := bindable[line][p.Name]
			if !ok {
				t.Errorf("Boot %s: %s is in the extraction and not in the table", line, p.Name)
				continue
			}
			if got.typ != p.Type || got.deprecation != p.Deprecation {
				t.Errorf("Boot %s: %s differs from the extraction: %+v against %+v", line, p.Name, got, p)
			}
		}
	}
}

// TestEveryBindablePropertyIsClassified is the completeness check of
// the default-deny rule: every property the Boot jars of either line
// bind under a prefix the packs own is honoured, harmless (with its
// reason) or refused. A property of a newer Boot that is in none of
// them fails here until someone decides.
func TestEveryBindablePropertyIsClassified(t *testing.T) {
	counts := map[string]map[propClass]int{}
	for _, line := range lines {
		counts[line] = map[propClass]int{}
		names := make([]string, 0, len(bindable[line]))
		for n := range bindable[line] {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			class, why := classify(line, name)
			if why == "unclassified" {
				t.Errorf("Boot %s: %s is in no set (honoured, harmless with a reason, refused): add a rule to properties.go", line, name)
			}
			if class == classHarmless && why == "" {
				t.Errorf("Boot %s: %s is harmless without a reason", line, name)
			}
			counts[line][class]++
		}
	}
	t.Logf("properties by class: %v", counts)
}

// TestRefusedPropertiesAreRefusedByName sets every refused property of
// each line to a value no default has and checks the start is refused,
// naming the property; sets every harmless one and checks it is not.
func TestRefusedPropertiesAreRefusedByName(t *testing.T) {
	for _, line := range lines {
		for name := range bindable[line] {
			class, _ := classify(line, name)
			if class == classHonoured {
				continue
			}
			get := func(key string) (string, bool) {
				if key == name {
					return "jago-test-value", true
				}
				return "", false
			}
			_, err := ConfigFromProperties(bootOf(line), get)
			switch {
			case class == classRefused && (err == nil || !strings.Contains(err.Error(), name)):
				t.Errorf("Boot %s: %s is refused, and the start answered %v", line, name, err)
			case class == classHarmless && err != nil:
				t.Errorf("Boot %s: %s is harmless, and the start answered %v", line, name, err)
			}
		}
	}
}

// TestRefusedPropertyAtItsDefault: a refused property set to Spring's
// own default changes nothing, so it is accepted.
func TestRefusedPropertyAtItsDefault(t *testing.T) {
	for _, c := range []struct{ line, name, value string }{
		{"3.5", "server.compression.enabled", "false"},
		{"3.5", "server.servlet.encoding.charset", "UTF-8"},
		{"3.5", "server.servlet.encoding.enabled", "true"},
		{"3.5", "server.tomcat.max-http-form-post-size", "2MB"},
		{"3.5", "spring.mvc.pathmatch.matching-strategy", "path_pattern_parser"},
		{"3.5", "spring.mvc.pathmatch.matching-strategy", "ant_path_matcher"},
		{"3.5", "spring.mvc.hiddenmethod.filter.enabled", "false"},
		{"4.0", "server.error.include-stacktrace", "x"}, // Boot 4 does not bind it: ignored
		{"3.5", "server.error.include-stacktrace", "never"},
		{"4.0", "spring.web.error.include-stacktrace", "never"},
	} {
		get := func(key string) (string, bool) {
			if key == c.name {
				return c.value, true
			}
			return "", false
		}
		if _, err := ConfigFromProperties(c.line, get); err != nil {
			t.Errorf("Boot %s: %s=%s: %v", c.line, c.name, c.value, err)
		}
	}
	// And away from it, refused.
	for _, c := range []struct{ line, name, value string }{
		{"3.5", "server.compression.enabled", "true"},
		{"4.0", "server.compression.enabled", "true"},
		{"3.5", "server.servlet.encoding.charset", "ISO-8859-1"},
		{"3.5", "server.servlet.encoding.force", "true"},
		{"4.0", "spring.servlet.encoding.charset", "ISO-8859-1"},
		{"4.0", "spring.servlet.encoding.force", "true"},
		{"3.5", "server.tomcat.max-http-form-post-size", "1MB"},
		{"3.5", "server.tomcat.max-swallow-size", "1MB"},
		{"3.5", "spring.mvc.hiddenmethod.filter.enabled", "true"},
		{"3.5", "spring.web.locale", "fr"},
		{"3.5", "spring.mvc.pathmatch.matching-strategy", "regex"},
		{"3.5", "server.error.include-stacktrace", "always"},
		{"4.0", "spring.web.error.include-stacktrace", "always"},
		{"3.5", "server.servlet.context-parameters.a", "b"},
	} {
		keys := func() []string { return []string{c.name} }
		get := func(key string) (string, bool) {
			if key == c.name {
				return c.value, true
			}
			return "", false
		}
		if _, err := ConfigFromSource(c.line, &PropertySource{Get: get, Keys: keys}); err == nil || !strings.Contains(err.Error(), c.name) {
			t.Errorf("Boot %s: %s=%s should be refused by name: %v", c.line, c.name, c.value, err)
		}
	}
}

// TestRelaxedAndMapProperties: with a source that lists its keys, a
// property is found in any of the binder's spellings, and the entries
// of a map-valued property (whose keys the application invents) are
// seen under the property's rule.
func TestRelaxedAndMapProperties(t *testing.T) {
	values := map[string]string{
		"server.compression.minResponseSize":                     "1KB", // harmless: inert
		"server.Compression.Enabled":                             "true",
		"spring.mvc.contentnegotiation.media-types.xml":          "application/xml",
		"spring.mvc.contentnegotiation.mediaTypes.yaml":          "text/yaml",
		"server.servlet.session.cookie.same-site":                "lax",
		"spring.jackson.serialization.write-dates-as-timestamps": "false",
	}
	for key, want := range map[string]string{
		"server.Compression.Enabled":                    "server.compression.enabled",
		"spring.mvc.contentnegotiation.media-types.xml": "spring.mvc.contentnegotiation.media-types.xml",
		"server.servlet.session.cookie.same-site":       "server.servlet.session.cookie.same-site",
	} {
		only := map[string]string{key: values[key]}
		src := &PropertySource{
			Get:  func(k string) (string, bool) { v, ok := only[k]; return v, ok },
			Keys: func() []string { return []string{key} },
		}
		if _, err := ConfigFromSource("3.5", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want a refusal naming %s, got %v", key, want, err)
		}
	}
	// A key the binder would not bind (or that is inert) is accepted.
	for _, key := range []string{"server.compression.minResponseSize", "spring.jackson.serialization.write-dates-as-timestamps"} {
		only := map[string]string{key: values[key]}
		src := &PropertySource{
			Get:  func(k string) (string, bool) { v, ok := only[k]; return v, ok },
			Keys: func() []string { return []string{key} },
		}
		if _, err := ConfigFromSource("3.5", src); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
}

// profileProperties reads a recorder profile's properties file.
func profileProperties(t *testing.T, profile string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata/recorder/src/main/resources", "application-"+profile+".properties"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(k, "#") {
			out[k] = v
		}
	}
	return out
}

// TestHonouredPropertiesHaveRecordings: an honoured property is held to
// real Spring by a recorder profile that sets it, recorded on the line
// it applies to, beside a baseline profile that sets nothing.
func TestHonouredPropertiesHaveRecordings(t *testing.T) {
	for i := range propertyRules {
		r := &propertyRules[i]
		if r.class != classHonoured {
			continue
		}
		if r.evidence == "" || r.baseline == "" {
			t.Errorf("%s is honoured with no evidence and baseline", r.match)
			continue
		}
		if r.evidence == "listener" {
			continue // TestListenerPropertiesHaveEffect
		}
		props := profileProperties(t, r.evidence)
		found := false
		for k := range props {
			if k == r.match || strings.HasPrefix(k, r.match+".") || (strings.HasSuffix(r.match, ".") && strings.HasPrefix(k, r.match)) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s is honoured, and the recorder profile %s does not set it", r.match, r.evidence)
		}
		for _, line := range lines {
			if !r.appliesTo(line) {
				continue
			}
			for _, profile := range []string{r.evidence, r.baseline} {
				dir := filepath.Join("testdata/fixtures", "boot-"+line, profile)
				if strings.HasPrefix(r.evidence, "jp-") {
					dir = filepath.Join("../json/testdata/fixtures", "boot-"+line, profile)
				}
				if _, err := os.Stat(dir); err != nil {
					t.Errorf("%s is honoured on Boot %s, and %s was not recorded there", r.match, line, dir)
				}
			}
		}
	}
}

// TestHonouredPropertiesHaveEffect: the effect of an honoured property
// is recorded. A property of the web layer: real Spring answered some
// request differently with it set than with the baseline profile, which
// answered the same requests with nothing set. A spring.jackson property:
// what the witness recorded of the application's mapper, or what Jackson
// did with an input of rt/json's property-effects.txt, differs from the
// baseline's. The profile's own exchanges are replayed by TestFixtures
// (rt/json's TestFixtures for the mapper's).
func TestHonouredPropertiesHaveEffect(t *testing.T) {
	for i := range propertyRules {
		r := &propertyRules[i]
		if r.class != classHonoured || r.evidence == "listener" {
			continue
		}
		for _, line := range lines {
			if !r.appliesTo(line) {
				continue
			}
			name := fmt.Sprintf("%s/boot-%s", r.match, line)
			if strings.HasPrefix(r.evidence, "jp-") {
				if !jacksonEffect(t, line, r.evidence, r.baseline) {
					t.Errorf("%s: the recording of %s answers as %s does: no effect", name, r.evidence, r.baseline)
				}
				continue
			}
			if !webEffect(t, line, r.evidence, r.baseline) {
				t.Errorf("%s: Spring answered every request of %s as it did of %s: no effect", name, r.evidence, r.baseline)
			}
		}
	}
}

// webEffect reports whether some exchange of a list recorded under both
// profiles differs in status, headers (the clock and the session id
// aside) or body.
func webEffect(t *testing.T, line, profile, baseline string) bool {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join("testdata/fixtures", "boot-"+line, profile, "*.json"))
	clock := regexp.MustCompile(`\d{4}-\d\d-\d\dT[0-9:.]+(?:Z|\+00:00)|=[0-9A-F]{32}|(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun), \d\d \w{3} \d{4} [0-9:]+ GMT|<div id='created'>[^<]*</div>`)
	render := func(e *fixture.Exchange) string {
		var b strings.Builder
		fmt.Fprintf(&b, "%d|", e.Response.Status)
		for _, k := range fixture.SortedKeys(e.Response.Headers) {
			if k == "Date" || k == "Content-Length" || k == "Transfer-Encoding" {
				continue
			}
			fmt.Fprintf(&b, "%s=%q|", k, e.Response.Headers[k])
		}
		b.Write(e.Response.Body)
		return clock.ReplaceAllString(b.String(), "<v>")
	}
	for _, file := range files {
		name := filepath.Base(file)
		if strings.HasPrefix(name, "witness-") {
			continue
		}
		got, err := fixture.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		base, err := fixture.Load(filepath.Join("testdata/fixtures", "boot-"+line, baseline, name))
		if err != nil {
			continue // a list the baseline did not answer
		}
		for i := range got.Exchange {
			if i < len(base.Exchange) && render(&got.Exchange[i]) != render(&base.Exchange[i]) {
				return true
			}
		}
	}
	return false
}

// jacksonEffect reports whether the profile's mapper, as the witness
// recorded it, or any case of property-effects.txt, differs from the
// baseline's.
func jacksonEffect(t *testing.T, line, profile, baseline string) bool {
	t.Helper()
	read := func(p string) (mapper string, cases string) {
		dir := filepath.Join("../json/testdata/fixtures", "boot-"+line, p)
		data, err := os.ReadFile(filepath.Join(dir, "witness-json.json"))
		if err != nil {
			t.Fatal(err)
		}
		var d struct {
			Mapper json.RawMessage `json:"mapper"`
			Types  json.RawMessage `json:"types"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatal(err)
		}
		cdata, err := os.ReadFile(filepath.Join(dir, "property-effects.json"))
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			Cases []struct {
				ID    string          `json:"id"`
				Read  json.RawMessage `json:"read"`
				Write json.RawMessage `json:"write"`
			} `json:"cases"`
		}
		if err := json.Unmarshal(cdata, &c); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, x := range c.Cases {
			fmt.Fprintf(&b, "%s %s %s\n", x.ID, x.Read, x.Write)
		}
		return string(d.Mapper) + string(d.Types), b.String()
	}
	pm, pc := read(profile)
	bm, bc := read(baseline)
	return pm != bm || pc != bc
}

// TestRemovedPropertiesAreIgnored: the recorder's "removed" profile
// sets properties Boot no longer binds (deprecation level error). Real
// Spring answered every request of the profile as if none were set, and
// the pack classifies each as harmless on both lines.
func TestRemovedPropertiesAreIgnored(t *testing.T) {
	props := profileProperties(t, "removed")
	if len(props) < 10 {
		t.Fatalf("the removed profile sets %d properties", len(props))
	}
	for _, line := range lines {
		for name := range props {
			class, why := classify(line, name)
			if class != classHarmless || !strings.Contains(why, "removed") {
				t.Errorf("Boot %s: %s is %s (%s), want harmless as removed", line, name, class, why)
			}
		}
		if _, err := ConfigFromProperties(line, func(k string) (string, bool) { v, ok := props[k]; return v, ok }); err != nil {
			t.Errorf("Boot %s: %v", line, err)
		}
	}
}

// TestReviewedSilentAcceptances covers, by name, the properties the
// review found accepted without effect: each is now refused, honoured
// or harmless for a stated reason.
func TestReviewedSilentAcceptances(t *testing.T) {
	want := map[string]propClass{
		"server.compression.enabled":                             classRefused,
		"server.compression.mime-types":                          classHarmless,
		"server.compression.min-response-size":                   classHarmless,
		"server.servlet.encoding.charset":                        classRefused,
		"server.servlet.encoding.force":                          classRefused,
		"server.tomcat.max-http-form-post-size":                  classRefused,
		"server.tomcat.max-swallow-size":                         classRefused,
		"spring.mvc.format.date":                                 classHarmless,
		"spring.mvc.format.date-time":                            classHarmless,
		"spring.jackson.serialization.write-dates-as-timestamps": classHonoured,
		"spring.jackson.default-property-inclusion":              classHonoured,
		"spring.jackson.serialization.write-dates-with-zone-id":  classHonoured, // refused by rt/json, by name
		"spring.mvc.hiddenmethod.filter.enabled":                 classRefused,
		"spring.mvc.async.request-timeout":                       classHarmless,
		"spring.mvc.log-resolved-exception":                      classHarmless,
		"spring.web.locale":                                      classRefused,
		"server.max-http-request-header-size":                    classHonoured,
	}
	for name, class := range want {
		for _, line := range lines {
			if class == classHarmless && !harmlessShown[line] {
				continue // refused there until a recording shows otherwise
			}
			if line != "3.5" && strings.HasPrefix(name, "server.servlet.encoding.") {
				// Boot 4 binds spring.servlet.encoding.* and has dropped these
				// (deprecation level error): the latin profile shows it ignores them.
				continue
			}
			if got, why := classify(line, name); got != class {
				t.Errorf("Boot %s: %s is %s (%s), want %s", line, name, got, why, class)
			}
		}
	}
}

// TestRulesAreOrdered: a rule that can never match is a mistake.
func TestRulesAreOrdered(t *testing.T) {
	for i := range propertyRules {
		for j := 0; j < i; j++ {
			a, b := &propertyRules[j], &propertyRules[i]
			if strings.HasSuffix(a.match, ".") && strings.HasPrefix(b.match, a.match) && a.appliesTo("3.5") == b.appliesTo("3.5") &&
				a.appliesTo("4.0") == b.appliesTo("4.0") && len(a.lines) == len(b.lines) {
				t.Errorf("rule %q is shadowed by %q", b.match, a.match)
			}
		}
	}
	_ = fmt.Sprint
}

// TestPropertyClassCounts logs how many bound properties each line has in
// each class (the README's table).
func TestPropertyClassCounts(t *testing.T) {
	for _, line := range lines {
		var n [4]int
		for name := range bindable[line] {
			c, _ := classify(line, name)
			n[c]++
		}
		t.Logf("boot-%s: %d honoured, %d harmless, %d refused (%d bound)", line, n[classHonoured], n[classHarmless], n[classRefused], len(bindable[line]))
	}
}
