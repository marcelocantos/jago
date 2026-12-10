// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
)

// What can change the environment or the bean factory before or during
// the context's refresh without a bean candidate showing it (second
// review, finding 1; internal/gen/DECISIONS.md G28). Each one the build
// does not model is a participant question.

const (
	typeSpringApplication = "org/springframework/boot/SpringApplication"
	typeAppBuilder        = "org/springframework/boot/builder/SpringApplicationBuilder"
	annPropertySource     = "org/springframework/context/annotation/PropertySource"
)

// mainHarmless are the members of SpringApplication a main method may
// call without changing what Spring builds: starting it, and the
// banner, which only writes to the console (logs are not compared,
// docs/design/generator.md).
var mainHarmless = map[string]string{
	typeSpringApplication + ".run":           "starts the application",
	typeSpringApplication + ".<init>":        "constructs the application from its primary sources",
	typeSpringApplication + ".setBannerMode": "chooses where the banner is printed: console output only, which the oracle does not compare",
	typeAppBuilder + ".<init>":               "constructs the builder from its primary sources",
	typeAppBuilder + ".run":                  "starts the application",
	typeAppBuilder + ".bannerMode":           "chooses where the banner is printed: console output only",
}

// factoriesKeys are the spring.factories keys whose entries take part
// in the environment's preparation or the context's refresh.
var factoriesKeys = []string{
	"org.springframework.boot.env.EnvironmentPostProcessor",
	"org.springframework.boot.EnvironmentPostProcessor",
	"org.springframework.context.ApplicationContextInitializer",
	"org.springframework.context.ApplicationListener",
	"org.springframework.boot.env.PropertySourceLoader",
	"org.springframework.boot.context.config.ConfigDataLoader",
	"org.springframework.boot.context.config.ConfigDataLocationResolver",
	"org.springframework.boot.SpringApplicationRunListener",
	"org.springframework.boot.BootstrapRegistryInitializer",
	"org.springframework.boot.bootstrap.BootstrapRegistryInitializer",
}

// bootJar matches Spring Boot's own jars, whose entries are Boot's
// startup: rt/config is held to recordings of the environment they
// prepare, and packs/participants.yaml lists the beans they register.
var bootJar = regexp.MustCompile(`^spring-boot(-[a-z0-9-]+)?-\d`)

// runtimeSources are property sources Spring Boot adds at run time
// that the configuration environment does not hold: the web server's
// bound ports, the servlet context's (empty, in an executable jar)
// init parameters, and the management server's child context.
var runtimeSources = map[string]string{
	"server.ports":             "the ports the web server bound (local.server.port)",
	"servletConfigInitParams":  "the servlet config's init parameters, empty in an executable jar",
	"servletContextInitParams": "the servlet context's init parameters, empty in an executable jar",
	"Management Server":        "the management server's child context",
	"configurationProperties":  "the attached view of every other source",
}

// bootstrapParticipants finds, in the application's own code and jars,
// what customises SpringApplication, contributes to the environment or
// to the refresh through spring.factories, or adds a @PropertySource,
// and every property source Spring had under a reference configuration
// that the build's environment does not.
func bootstrapParticipants(st *State, u *spring.Universe, refs []*referenceEnv) []Participant {
	ix := st.Analysis.Ix
	app := st.App
	var out []Participant
	all := []string{}
	for _, r := range refs {
		all = append(all, r.rc.Name)
	}
	add := func(p Participant) {
		p.Can = "changes the environment or the bean factory before or during the context's refresh, where no bean candidate shows it"
		out = append(out, p)
	}
	// SpringApplication customised from main.
	if u.MainClass != "" {
		for _, call := range mainCalls(ix, u.MainClass) {
			if _, ok := mainHarmless[call]; ok {
				continue
			}
			add(Participant{Class: "main:" + call, Kind: "main", Source: u.MainClass, Why: "the main method calls " + strings.ReplaceAll(call, "/", ".") + ", which customises SpringApplication and is not modelled"})
		}
	}
	// spring.factories entries outside Spring Boot's own jars.
	type entry struct{ jar, key, class string }
	var entries []entry
	for _, f := range app.LibMeta["META-INF/spring.factories"] {
		for key, vals := range parseFactoriesText(f.Data) {
			for _, v := range vals {
				entries = append(entries, entry{f.Jar, key, v})
			}
		}
	}
	if data, ok := app.Resources["META-INF/spring.factories"]; ok {
		for key, vals := range parseFactoriesText(data) {
			for _, v := range vals {
				entries = append(entries, entry{"the application", key, v})
			}
		}
	}
	for _, e := range entries {
		wanted := false
		for _, k := range factoriesKeys {
			wanted = wanted || e.key == k
		}
		if !wanted || bootJar.MatchString(e.jar) {
			continue
		}
		add(Participant{Class: "factories:" + e.key + "=" + e.class, Kind: "factories", Source: e.jar, Why: "spring.factories in " + e.jar + " registers " + e.class + " as " + e.key})
	}
	// @PropertySource on the application's classes.
	for _, n := range app.AppClasses() {
		if ix.Has(app.Classes[n].Class.Annotations, annPropertySource) {
			add(Participant{Class: "property-source-annotation:" + strings.ReplaceAll(n, "/", "."), Kind: "property-source", Source: n, Why: "@PropertySource adds a property source the build's environment does not read"})
		}
	}
	// Property sources Spring had that the build's environment lacks.
	missing := map[string][]string{}
	for _, r := range refs {
		have := map[string]bool{}
		for _, s := range r.env.Sources() {
			have[s] = true
		}
		for _, s := range r.facts.Sources {
			if !have[s] && runtimeSources[s] == "" {
				missing[s] = append(missing[s], r.rc.Name)
			}
		}
	}
	for _, s := range sortedKeys(missing) {
		add(Participant{Class: "property-source:" + s, Kind: "property-source", Source: "the witness", Why: fmt.Sprintf("Spring's environment had property source %q under %v, which the build's environment does not hold", s, missing[s])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Class < out[j].Class })
	_ = all
	return out
}

// mainCalls lists the SpringApplication and SpringApplicationBuilder
// members (owner.name) the main class's code calls, following the
// application's own methods it calls.
func mainCalls(ix *spring.Index, mainClass string) []string {
	app := ix.App
	seen := map[string]bool{}
	calls := map[string]bool{}
	var visit func(class, name, desc string)
	visit = func(class, name, desc string) {
		k := class + "." + name + desc
		if seen[k] {
			return
		}
		seen[k] = true
		e, ok := app.Classes[class]
		if !ok {
			return
		}
		var m *classfile.Member
		for _, mm := range e.Class.Methods {
			if mm.Name == name && mm.Descriptor == desc {
				m = mm
			}
		}
		if m == nil || m.Code == nil {
			return
		}
		for _, ref := range m.Code.Refs {
			if !ref.IsInvoke() || ref.Op == classfile.OpInvokedynamic {
				if ref.Op == classfile.OpInvokedynamic {
					// Lambda bodies of the class run where they are called.
					for _, lm := range e.Class.Methods {
						if strings.HasPrefix(lm.Name, "lambda$") {
							visit(class, lm.Name, lm.Descriptor)
						}
					}
				}
				continue
			}
			o := ref.Member.Owner
			switch {
			case o == typeSpringApplication || ix.IsA(o, typeSpringApplication):
				calls[typeSpringApplication+"."+ref.Member.Name] = true
			case o == typeAppBuilder || ix.IsA(o, typeAppBuilder):
				calls[typeAppBuilder+"."+ref.Member.Name] = true
			default:
				if oe, ok := app.Classes[o]; ok && oe.Origin == "app" {
					visit(o, ref.Member.Name, ref.Member.Descriptor)
				}
			}
		}
	}
	visit(mainClass, "main", "([Ljava/lang/String;)V")
	out := make([]string, 0, len(calls))
	for c := range calls {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// parseFactoriesText reads a spring.factories file.
func parseFactoriesText(data []byte) map[string][]string {
	out := map[string][]string{}
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\\\n", "")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out[strings.TrimSpace(k)] = append(out[strings.TrimSpace(k)], x)
			}
		}
	}
	return out
}
