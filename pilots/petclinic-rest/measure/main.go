// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command measure runs the original spring-petclinic-rest with a
// definition-phase participant left out of the application context and
// has the oracle replay the suite against it. An assertion in
// decisions.yaml that a participant "changes nothing the converted
// operations do" is accepted only with this measurement
// (decisions.Measurement): the reasoning those assertions began with was
// refuted three times in sixteen (🎯T29.1).
//
// For each participant it writes <out>/<slug>.json: the oracle's report
// with a "measurement" member naming the participant, the beans left
// out and the jar. A participant whose omission changes an answer, or
// stops the application starting, gets a report that records it, and
// no assertion can rest on that report.
//
//	measure -jar $PILOT_JAR -java-home $JAVA_HOME -oracle bin/jago-oracle \
//	    -suite corpus/suites/spring-petclinic-rest -stand pilots/petclinic-rest/measure/stand-omit.yaml \
//	    -work $SCRATCH/measure -out pilots/petclinic-rest/measurements [-only substring] [-j 3]
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/child"
)

// participant is what to leave out for one decision.
type participant struct {
	id string
	// omit are bean definitions removed; downgrade maps a definition to
	// the class it gets instead.
	omit      []string
	downgrade map[string]string
	// refuted marks a participant whose assertion this measurement
	// refuted (🎯T29.1): the omission must change an answer or stop
	// the application starting. Its report stays as the record, and
	// it is the control that shows the tool leaves something out.
	refuted bool
}

// participants are the definition-phase participants whose assertions
// decisions.yaml makes. The bean names are the ones the witness boot
// records (pilots/petclinic-rest/facts/reference.json).
var participants = []participant{
	{id: "participant:org.springdoc.webmvc.core.configuration.SpringDocWebMvcConfiguration#springDocApiVersionCustomizer", omit: []string{"springDocApiVersionCustomizer"}},
	{id: "participant:org.springframework.boot.actuate.autoconfigure.web.server.ManagementContextAutoConfiguration$SameManagementContextConfiguration#org.springframework.boot.actuate.autoconfigure.web.server.ManagementContextAutoConfiguration$SameManagementContextConfiguration",
		omit: []string{"org.springframework.boot.actuate.autoconfigure.web.server.ManagementContextAutoConfiguration$SameManagementContextConfiguration"}},
	{id: "participant:org.springframework.boot.data.autoconfigure.metrics.DataRepositoryMetricsAutoConfiguration#metricsRepositoryMethodInvocationListenerBeanPostProcessor", omit: []string{"metricsRepositoryMethodInvocationListenerBeanPostProcessor"}},
	// The selector registers no bean of its own; what it registers is the
	// six infrastructure beans the witness saw with no static candidate.
	{id: "participant:org.springframework.boot.data.jpa.autoconfigure.DataJpaRepositoriesAutoConfiguration$JpaRepositoriesImportSelector",
		omit: []string{"data-jpa.repository-aot-processor#0", "jpaContext", "jpaMappingContext", "jpaSharedEM_entityManagerFactory",
			"org.springframework.data.jpa.repository.support.JpaEvaluationContextExtension", "org.springframework.data.jpa.util.JpaMetamodelCacheCleanup"}},
	{id: "participant:org.springframework.boot.health.autoconfigure.actuate.endpoint.HealthEndpointConfiguration#healthEndpointGroupMembershipValidator", omit: []string{"healthEndpointGroupMembershipValidator"}},
	{id: "participant:org.springframework.boot.health.autoconfigure.actuate.endpoint.HealthEndpointConfiguration#healthEndpointGroupsBeanPostProcessor", omit: []string{"healthEndpointGroupsBeanPostProcessor"}},
	{id: "participant:org.springframework.boot.jdbc.autoconfigure.DataSourceConfiguration$Hikari#jdbcConnectionDetailsHikariBeanPostProcessor", omit: []string{"jdbcConnectionDetailsHikariBeanPostProcessor"}},
	{id: "participant:org.springframework.boot.micrometer.metrics.autoconfigure.MetricsAutoConfiguration#meterRegistryPostProcessor", omit: []string{"meterRegistryPostProcessor"}},
	{id: "participant:org.springframework.boot.micrometer.observation.autoconfigure.ObservationAutoConfiguration#observationRegistryPostProcessor", omit: []string{"observationRegistryPostProcessor"}},
	{id: "participant:org.springframework.boot.persistence.autoconfigure.PersistenceExceptionTranslationAutoConfiguration#persistenceExceptionTranslationPostProcessor", omit: []string{"persistenceExceptionTranslationPostProcessor"}},
	{id: "participant:org.springframework.boot.webmvc.autoconfigure.WebMvcObservationAutoConfiguration#webMvcObservationFilter", omit: []string{"webMvcObservationFilter"}},
	// Without any auto-proxy creator nothing is @Transactional and no
	// method security applies, which is not what the assertion is about:
	// it says the AspectJ-aware creator adds nothing to the
	// infrastructure one Spring would register for the advisors.
	{id: "participant:org.springframework.context.annotation.AspectJAutoProxyRegistrar#org.springframework.aop.config.internalAutoProxyCreator",
		downgrade: map[string]string{"org.springframework.aop.config.internalAutoProxyCreator": "org.springframework.aop.framework.autoproxy.InfrastructureAdvisorAutoProxyCreator"}},
	{id: "participant:org.springframework.data.web.config.ProjectingArgumentResolverRegistrar#projectingArgumentResolverBeanPostProcessor", omit: []string{"projectingArgumentResolverBeanPostProcessor"}},
}

var refuted = []participant{
	// Spring's JpaTransactionManager opens an EntityManager on every
	// call; the factory's absence aborts startup.
	{id: "participant:org.springframework.boot.hibernate.autoconfigure.HibernateJpaConfiguration#entityManagerFactory", omit: []string{"entityManagerFactory"}, refuted: true},
	// OwnersApi is @Validated: POST /api/owners/-1/pets/1/visits is a
	// 500 ConstraintViolationException with it and a 201 and an insert
	// without it.
	{id: "participant:org.springframework.boot.validation.autoconfigure.ValidationAutoConfiguration#methodValidationPostProcessor", omit: []string{"methodValidationPostProcessor"}, refuted: true},
	// authorizeReturnObjectHintsRegistrar needs it: startup aborts.
	{id: "participant:org.springframework.security.config.annotation.method.configuration.AuthorizationProxyConfiguration#authorizationProxyFactory", omit: []string{"authorizationProxyFactory"}, refuted: true},
}

func main() {
	var jar, javaHome, oracle, suite, stand, work, out, only string
	var jobs int
	var tie bool
	flag.StringVar(&jar, "jar", os.Getenv("PILOT_JAR"), "the original application's jar")
	flag.StringVar(&javaHome, "java-home", os.Getenv("JAVA_HOME"), "a JDK 21")
	flag.StringVar(&oracle, "oracle", "bin/jago-oracle", "the oracle")
	flag.StringVar(&suite, "suite", "corpus/suites/spring-petclinic-rest", "the suite directory (suite.yaml and reference/)")
	flag.StringVar(&stand, "stand", "pilots/petclinic-rest/measure/stand-omit.yaml", "the stand that leaves beans out")
	flag.StringVar(&work, "work", "", "scratch directory")
	flag.StringVar(&out, "out", "pilots/petclinic-rest/measurements", "where the measurements go")
	flag.StringVar(&only, "only", "", "measure only the participants whose id contains this")
	flag.IntVar(&jobs, "j", 2, "participants measured at once")
	flag.BoolVar(&tie, "tie", false, "only tie the differences of the measurements already in -out to their requests (a measurement run before the tool did)")
	flag.Parse()
	if tie {
		files, _ := filepath.Glob(filepath.Join(out, "*.json"))
		for _, f := range files {
			report := map[string]any{}
			data, err := os.ReadFile(f)
			fatal(err)
			fatal(json.Unmarshal(data, &report))
			tieRequests(report, filepath.Join(suite, "reference", "cases"))
			data, err = json.MarshalIndent(report, "", "  ")
			fatal(err)
			fatal(os.WriteFile(f, append(data, '\n'), 0o644))
		}
		return
	}
	if jar == "" || javaHome == "" || work == "" {
		fatal(fmt.Errorf("-jar, -java-home and -work are required"))
	}
	for _, p := range []*string{&jar, &oracle, &suite, &stand, &work, &out} {
		abs, err := filepath.Abs(*p)
		fatal(err)
		*p = abs
	}
	fatal(os.MkdirAll(work, 0o755))
	fatal(os.MkdirAll(out, 0o755))
	omitJar, err := buildOmitJar(jar, javaHome, work)
	fatal(err)
	jarSum, err := sha256File(jar)
	fatal(err)

	var todo []participant
	for _, p := range append(append([]participant{}, participants...), refuted...) {
		if only == "" || strings.Contains(p.id, only) {
			todo = append(todo, p)
		}
	}
	results := make([]string, len(todo))
	bad := make([]bool, len(todo))
	var wg sync.WaitGroup
	sem := make(chan struct{}, jobs)
	for i, p := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i], bad[i] = measure(p, jar, jarSum, javaHome, omitJar, oracle, suite, stand, work, out)
			fmt.Println(results[i])
		}()
	}
	wg.Wait()
	sort.Strings(results)
	fmt.Printf("measured %d participants\n", len(results))
	for _, b := range bad {
		if b {
			os.Exit(1)
		}
	}
}

// slug names a participant's files: the bean method after the "#", or
// for a class that is its own bean (class#class) the class's last name.
func slug(id string) string {
	s := id[strings.LastIndexByte(id, '#')+1:]
	return s[strings.LastIndexAny(s, "$.")+1:]
}

// measure replays the suite against the application without p and
// writes the measurement.
// The second result is true when the measurement is not what its
// participant's row expects: a refuted one that passed (the omission
// left nothing out), or an asserted one that did not pass (its assertion
// cannot stand).
func measure(p participant, jar, jarSum, javaHome, omitJar, oracle, suite, stand, work, out string) (string, bool) {
	name := slug(p.id)
	dir := filepath.Join(work, name)
	os.RemoveAll(dir)
	fatal(os.MkdirAll(dir, 0o755))
	var downgrade []string
	var omitted []string
	omitted = append(omitted, p.omit...)
	for k, v := range p.downgrade {
		downgrade = append(downgrade, k+"="+v)
		omitted = append(omitted, k+" -> "+v)
	}
	reportFile := filepath.Join(dir, "report.json")
	cmd := child.Command(oracle, "replay", "--suite", filepath.Join(suite, "suite.yaml"), "--stand", stand,
		"--ref", filepath.Join(suite, "reference"), "--noise", filepath.Join(suite, "reference", "noise.json"),
		"--report", reportFile, "--repeat=false")
	cmd.Env = append(os.Environ(), "JAVA_HOME="+javaHome, "PILOT_JAR="+jar, "MEASURE_JAR="+omitJar,
		"JAGO_OMIT="+strings.Join(p.omit, ","), "JAGO_DOWNGRADE="+strings.Join(downgrade, ","))
	logf, err := os.Create(filepath.Join(dir, "oracle.log"))
	fatal(err)
	cmd.Stdout, cmd.Stderr = logf, logf
	// 0 is no difference, 1 differences, 2 could not judge: the report
	// tells those apart. Any other end (a crash, a kill, no oracle) leaves
	// no verdict, whatever report is in the directory.
	oracleErr := cmd.Run()
	logf.Close()
	if oracleErr != nil {
		var ee *exec.ExitError
		if !errors.As(oracleErr, &ee) || ee.ExitCode() < 0 || ee.ExitCode() > 2 {
			os.Remove(reportFile)
		}
	}

	report := map[string]any{}
	if data, err := os.ReadFile(reportFile); err == nil {
		fatal(json.Unmarshal(data, &report))
	} else {
		// The application did not start, or the oracle could not
		// judge: say so, with no case that passed.
		tail, _ := os.ReadFile(filepath.Join(dir, "oracle.log"))
		if len(tail) > 2000 {
			tail = tail[len(tail)-2000:]
		}
		report = map[string]any{"result": "error", "passed": 0, "failed": 0, "errors": 1, "cases": []any{}, "detail": string(tail)}
	}
	tieRequests(report, filepath.Join(suite, "reference", "cases"))
	report["measurement"] = map[string]any{"participant": p.id, "omitted": omitted, "jar_sha256": jarSum, "stand": filepath.Base(stand)}
	data, err := json.MarshalIndent(report, "", "  ")
	fatal(err)
	file := filepath.Join(out, name+".json")
	fatal(os.WriteFile(file, append(data, '\n'), 0o644))
	os.RemoveAll(reportFile + ".recording")
	verdict := "same as the reference"
	passed := report["result"] == "pass"
	switch {
	case p.refuted && passed:
		verdict = "REFUTED PARTICIPANT PASSED: the omission measured nothing"
	case p.refuted:
		verdict = "refuted, as expected"
	case !passed:
		verdict = "DIFFERENT: an assertion about this participant cannot stand"
	}
	return fmt.Sprintf("%-40s %v passed %v failed %v errors %v: %s -> %s", name, report["result"], report["passed"], report["failed"], report["errors"], verdict, file), p.refuted == passed
}

// tieRequests records, on each difference of a failed case, the request
// of the step it was found at, read from the reference recording
// ("GET /petclinic/actuator/health"). The build counts a difference only
// when a converted operation serves that request: the hybrid answers the
// others from the Java service, with the participant present, so what a
// participant does to them is not what an assertion about the converted
// operations claims. A difference at no step stays untied and counts.
func tieRequests(report map[string]any, casesDir string) {
	cases, _ := report["cases"].([]any)
	for _, c := range cases {
		cm, _ := c.(map[string]any)
		diffs, _ := cm["differences"].([]any)
		if len(diffs) == 0 {
			continue
		}
		var ref struct {
			HTTP []struct {
				Step   int    `json:"step"`
				Method string `json:"method"`
				Path   string `json:"path"`
			} `json:"http"`
		}
		name, _ := cm["case"].(string)
		data, err := os.ReadFile(filepath.Join(casesDir, name+".json"))
		if err != nil || json.Unmarshal(data, &ref) != nil {
			continue
		}
		for _, d := range diffs {
			dm, _ := d.(map[string]any)
			step, _ := dm["step"].(string)
			var index int
			if _, err := fmt.Sscanf(step, "%d:", &index); err != nil {
				continue
			}
			for _, h := range ref.HTTP {
				if h.Step == index {
					dm["request"] = h.Method + " " + h.Path
				}
			}
		}
	}
}

// buildOmitJar compiles OmitBeans against the application's own Spring
// jars and registers it as an ApplicationContextInitializer.
func buildOmitJar(jar, javaHome, work string) (string, error) {
	src, err := filepath.Abs("pilots/petclinic-rest/measure/OmitBeans.java")
	if err != nil {
		return "", err
	}
	libs := filepath.Join(work, "libs")
	classes := filepath.Join(work, "classes")
	os.RemoveAll(classes)
	for _, d := range []string{libs, filepath.Join(classes, "META-INF")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", err
		}
	}
	run := func(name string, args ...string) error {
		if o, err := child.Command(name, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v\n%s", name, err, o)
		}
		return nil
	}
	if err := run("unzip", "-q", "-o", "-j", jar, "BOOT-INF/lib/spring-beans-*.jar", "BOOT-INF/lib/spring-context-*.jar", "BOOT-INF/lib/spring-core-*.jar", "-d", libs); err != nil {
		return "", err
	}
	if err := run(filepath.Join(javaHome, "bin", "javac"), "--release", "17", "-cp", filepath.Join(libs, "*"), "-d", classes, src); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(classes, "META-INF", "spring.factories"), []byte("org.springframework.context.ApplicationContextInitializer=jago.measure.OmitBeans\n"), 0o644); err != nil {
		return "", err
	}
	omitJar := filepath.Join(work, "omit-beans.jar")
	os.Remove(omitJar)
	if err := run(filepath.Join(javaHome, "bin", "jar"), "cf", omitJar, "-C", classes, "."); err != nil {
		return "", err
	}
	return omitJar, nil
}

func sha256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "measure:", err)
		os.Exit(2)
	}
}
