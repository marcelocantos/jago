// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"path"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/rt/telemetry"
)

const (
	webMvc6Provider = "io/opentelemetry/instrumentation/spring/autoconfigure/internal/instrumentation/webmvc/SpringWebMvc6InstrumentationAutoConfiguration"
	webMvc6Filter   = "io/opentelemetry/instrumentation/spring/webmvc/v6_0/WebMvcTelemetryProducingFilter"
)

// TelemetryFacts says the application's class path holds the OpenTelemetry
// starter's WebMvc6 provider, and that the Go runtime models it
// (rt/telemetry): the generated binary then registers the server-span
// filter itself.
type TelemetryFacts struct {
	// Jar is the jar the provider is registered from.
	Jar string
}

// Telemetry reports whether the assessment found the WebMvc6 provider
// registered and modeled. It is nil when there is none, or when the
// provider was refused.
func (ix *Index) Telemetry() *TelemetryFacts { return ix.telemetry }

// telemetryModeled decides the OpenTelemetry starter's WebMvc6 provider.
// Its one effect on the application's routes is the servlet filter that
// makes a server span for every request, and rt/telemetry models that
// filter against the JVM (rt/telemetry/README.md). So it is admitted when:
//
//   - the filter's library and the starter are the versions the oracle
//     recorded (a different version may make other spans: it is refused,
//     naming both versions);
//   - every OpenTelemetry property the reference configuration sets is
//     one the model honours or can ignore (telemetry.Refusals); with no
//     reference configuration the run's one gap names otel.*.
//
// Each property it cannot model is named instead of the provider.
func (c *registrationChannels) telemetryModeled(class, jar string) bool {
	provider := strings.ReplaceAll(class, "/", ".")
	if why := TelemetryUnmodeled(c.ix.App, class, jar); why != "" {
		c.telemetryWhy = []string{why}
		return false
	}
	// The settings are judged once per run, whichever metadata file lists
	// the provider.
	if !c.telemetryDecided {
		c.telemetryDecided = true
		tree, d := c.ix.PropertyTree("otel")
		if d.Decided {
			names := make([]string, 0, len(tree))
			values := map[string]string{}
			for name, v := range tree {
				names = append(names, "otel."+name)
				values["otel."+name] = v
			}
			sort.Strings(names)
			for _, refusal := range telemetry.Refusals(names, func(name string) (string, bool) { v, ok := values[name]; return v, ok }) {
				c.telemetryWhy = append(c.telemetryWhy, "unsupported OpenTelemetry setting "+refusal+
					" (the model of "+provider+" covers the properties in rt/telemetry/properties.go)")
			}
		}
	}
	if len(c.telemetryWhy) != 0 {
		return false
	}
	c.ix.telemetry = &TelemetryFacts{Jar: jar}
	return true
}

// telemetryProvider reports whether class is the provider telemetryModeled
// decides.
func telemetryProvider(class string) bool { return strings.TrimSpace(class) == webMvc6Provider }

// TelemetryUnmodeled says why the OpenTelemetry starter's WebMvc6
// provider (class, registered from jar) is not one the Go runtime
// models, or "" when it is: the model is held to the JVM at starter
// 2.33.0 only. jago try names the reason in place of the provider, and
// jago build refuses with it.
func TelemetryUnmodeled(app *appjar.App, class, jar string) string {
	provider := strings.ReplaceAll(class, "/", ".")
	filter := app.Classes[webMvc6Filter]
	switch {
	case filter == nil:
		return "unsupported provider " + provider + ": the filter's library (opentelemetry-spring-webmvc-6.0) is not on the class path, so there is nothing to model it against"
	case path.Base(filter.Origin) != "opentelemetry-spring-webmvc-6.0-"+telemetry.ScopeVersion+".jar",
		path.Base(jar) != "opentelemetry-spring-boot-autoconfigure-"+telemetry.DistroVersion+".jar":
		return "unsupported provider " + provider + ": modeled only against starter " + telemetry.DistroVersion +
			" (opentelemetry-spring-webmvc-6.0 " + telemetry.ScopeVersion + "), this class path has " + path.Base(jar) + " and " + path.Base(filter.Origin)
	}
	return ""
}

// TelemetryProviderClass and TelemetryFilterClass name the starter's
// WebMvc6 provider and filter.
const (
	TelemetryProviderClass = webMvc6Provider
	TelemetryFilterClass   = webMvc6Filter
)
