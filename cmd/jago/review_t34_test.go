package main

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// spring.temporal.workers registers workers by name. The packaged
// application.properties is only one place it can come from: the same
// key on the command line (or in the environment) has the same effect,
// and T32 decides Spring properties only against the reference
// configuration. Here the reference sets it; the starter's providers
// must stay refused (or the run must carry a gap), as they are when the
// packaged file sets it.
func TestReviewTemporalWorkersFromReferenceConfiguration(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	sources := temporalWitnessSources(bootDumpMain)
	sources["example/Ping.java"] = `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Ping { @GetMapping("/ping") public String ping() { return "pong"; } }`
	jar := fixture.jar(t, "example.App", sources, nil, libs)
	for _, tc := range []struct {
		name string
		ref  *spring.ReferenceConfig
	}{
		{"args", &spring.ReferenceConfig{Args: []string{
			"--spring.temporal.workers[0].task-queue=orders",
			"--spring.temporal.workers[0].workflow-classes=example.work.FlowImpl"}}},
		{"env", &spring.ReferenceConfig{Environ: []string{"SPRING_TEMPORAL_WORKERS_0_TASKQUEUE=orders"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep, _ := assess(tryOptions{Path: jar, Reference: tc.ref})
			refused := false
			for provider := range unsupportedProviders(rep.Diagnostic) {
				refused = refused || strings.HasPrefix(provider, "io.temporal.")
			}
			if !refused && !strings.Contains(rep.Diagnostic, "spring.temporal.workers") {
				t.Errorf("workers registered by name in the reference configuration were not named; status=%s totals=%+v\n%s", rep.Status, rep.Totals, renderTry(rep))
			}
		})
	}
}

// Without a reference configuration spring.temporal.workers is not
// decided from the packaged files: the run names it in its one
// configuration gap.
func TestTryTemporalWorkersWithoutReferenceAreNamed(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	jar := fixture.jar(t, "example.App", temporalWitnessSources(bootDumpMain), nil, libs)
	rep, _ := assess(tryOptions{Path: jar, NoReference: true})
	named := false
	for _, g := range configurationGaps(rep) {
		named = named || strings.Contains(g.Reason, "spring.temporal.workers (temporal)")
	}
	if !named || rep.Status == "complete" {
		t.Fatalf("no reference: want spring.temporal.workers named in the configuration gap; status=%s\n%s", rep.Status, renderTry(rep))
	}
}
