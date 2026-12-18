// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
)

// pilotJar locates a service jar the census built, under the directory
// JAGO_PILOT_INPUTS names (pilots/README.md says how to recreate it).
func pilotJar(t *testing.T, rel string) string {
	t.Helper()
	root := os.Getenv("JAGO_PILOT_INPUTS")
	if root == "" {
		root = "/Volumes/Storage/worktrees/jago-census"
	}
	p := filepath.Join(root, rel)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("%s: %v (set JAGO_PILOT_INPUTS to the census inputs; pilots/README.md says how to recreate them)", p, err)
	}
	return p
}

// participantFixture is one service with its witness facts, and what
// is expected to remain unmodelled there, each with why.
type participantFixture struct {
	name, jar, facts string
	// unmodelled are the active participants packs/participants.yaml
	// does not model, by class or bean; noCandidate the beans Spring
	// registered that no static candidate accounts for. Both are
	// ratchets: a change is deliberate.
	unmodelled  map[string]string
	noCandidate map[string]string
	// Partial lists registrations that were previously missing. Keep
	// checking their provenance even while the registrar stays open.
	partial map[string]string
}

var participantFixtures = []participantFixture{
	{
		name:  "spring-petclinic-rest",
		jar:   "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar",
		facts: "../../pilots/petclinic-rest/facts/reference.json",
		unmodelled: map[string]string{
			"org/springframework/boot/data/jpa/autoconfigure/DataJpaRepositoriesAutoConfiguration$JpaRepositoriesImportSelector": "registers a repository bean for every interface it finds by scanning, and the JPA infrastructure beans",
			"webMvcObservationFilter":                                    "a FilterRegistrationBean of ServerHttpObservationFilter; no pack records what it does to a request",
			"healthEndpointGroupMembershipValidator":                     "a SmartInitializingSingleton of the actuator's health endpoint (not modelled)",
			"healthEndpointGroupsBeanPostProcessor":                      "a BeanPostProcessor of the actuator's health groups (not modelled)",
			"jdbcConnectionDetailsHikariBeanPostProcessor":               "a BeanPostProcessor that applies JDBC connection details to the Hikari pool (not modelled)",
			"meterRegistryPostProcessor":                                 "a BeanPostProcessor that configures meter registries (not modelled)",
			"metricsRepositoryMethodInvocationListenerBeanPostProcessor": "a BeanPostProcessor that adds metrics to Spring Data repositories (not modelled)",
			"observationRegistryPostProcessor":                           "a BeanPostProcessor that configures the observation registry (not modelled)",
			"org.springframework.aop.config.internalAutoProxyCreator":    "the auto-proxy creator: proxies every bean an advisor applies to (not modelled as a processor)",
			"org.springframework.boot.actuate.autoconfigure.web.server.ManagementContextAutoConfiguration$SameManagementContextConfiguration": "a SmartInitializingSingleton of the actuator's management context (not modelled)",
			"persistenceExceptionTranslationPostProcessor": "a BeanPostProcessor that proxies @Repository beans to translate exceptions (not modelled)",
			"projectingArgumentResolverBeanPostProcessor":  "a BeanPostProcessor of Spring Data's web support (not modelled)",
			"springDocApiVersionCustomizer":                "a SmartInitializingSingleton of springdoc (not modelled)",
		},
		noCandidate: map[string]string{
			"data-jpa.repository-aot-processor#0": "JpaRepositoriesImportSelector",
			"jpaContext":                          "JpaRepositoriesImportSelector",
			"jpaMappingContext":                   "JpaRepositoriesImportSelector",
			"jpaSharedEM_entityManagerFactory":    "JpaRepositoriesImportSelector (EntityManagerBeanDefinitionRegistrarPostProcessor)",
			"org.springframework.data.jpa.repository.support.JpaEvaluationContextExtension": "JpaRepositoriesImportSelector",
			"org.springframework.data.jpa.util.JpaMetamodelCacheCleanup":                    "JpaRepositoriesImportSelector",
		},
	},
	{
		name:  "reitti",
		jar:   "reitti/src/target/reitti-app.jar",
		facts: "../../pilots/reitti/facts/default.json",
		unmodelled: map[string]string{
			"org/springframework/boot/data/redis/autoconfigure/DataRedisRepositoriesRegistrar":                                            "registers Redis repositories found by scanning, beyond the modelled infrastructure",
			"org/springframework/security/config/annotation/web/configuration/OAuth2ClientConfiguration$OAuth2ClientWebMvcImportSelector": "imports OAuth2 client MVC configuration in code",
			"authorizedClientManagerRegistrar":                           "a BeanDefinitionRegistryPostProcessor of Spring Security's OAuth2 client",
			"forwardedHeaderFilter":                                      "a FilterRegistrationBean of ForwardedHeaderFilter; no pack records what it does to a request",
			"webMvcObservationFilter":                                    "a FilterRegistrationBean of ServerHttpObservationFilter",
			"setupFilter":                                                "the application's own servlet filter",
			"magicLinkAuthenticationFilter":                              "the application's own servlet filter",
			"magicLinkSessionValidationFilter":                           "the application's own servlet filter",
			"tokenAuthenticationFilter":                                  "the application's own servlet filter",
			"urlTokenAuthenticationFilter":                               "the application's own servlet filter",
			"cacheInterceptor":                                           "a SmartInitializingSingleton: the caching advice (not modelled)",
			"healthEndpointGroupMembershipValidator":                     "a SmartInitializingSingleton of the actuator's health endpoint (not modelled)",
			"healthEndpointGroupsBeanPostProcessor":                      "a BeanPostProcessor of the actuator's health groups (not modelled)",
			"jdbcConnectionDetailsHikariBeanPostProcessor":               "a BeanPostProcessor that applies JDBC connection details to the Hikari pool (not modelled)",
			"meterRegistryPostProcessor":                                 "a BeanPostProcessor that configures meter registries (not modelled)",
			"metricsRepositoryMethodInvocationListenerBeanPostProcessor": "a BeanPostProcessor that adds metrics to Spring Data repositories (not modelled)",
			"observationRegistryPostProcessor":                           "a BeanPostProcessor that configures the observation registry (not modelled)",
			"org.springframework.aop.config.internalAutoProxyCreator":    "the auto-proxy creator: proxies every bean an advisor applies to (not modelled as a processor)",
			"org.springframework.boot.actuate.autoconfigure.web.server.ManagementContextAutoConfiguration$SameManagementContextConfiguration": "a SmartInitializingSingleton of the actuator's management context (not modelled)",
			"org.springframework.data.redis.config.internalRedisListenerAnnotationProcessor":                                                  "a BeanPostProcessor that registers @RedisListener methods (not modelled)",
			"org.springframework.scheduling.config.internalAsyncAnnotationProcessor":                                                          "a BeanPostProcessor that proxies @Async methods (not modelled)",
			"org.springframework.scheduling.config.internalScheduledAnnotationProcessor":                                                      "a BeanPostProcessor that schedules @Scheduled methods (not modelled)",
			"persistenceExceptionTranslationPostProcessor":                                                                                    "a BeanPostProcessor that proxies @Repository beans to translate exceptions (not modelled)",
			"projectingArgumentResolverBeanPostProcessor":                                                                                     "a BeanPostProcessor of Spring Data's web support (not modelled)",
			"quartzScheduler": "a FactoryBean (SchedulerFactoryBean) whose product is the Quartz scheduler",
		},
		partial: map[string]string{
			"data-redis.repository-aot-processor#0": "DataRedisRepositoriesRegistrar",
			"keyValueMappingContext":                "DataRedisRepositoriesRegistrar",
			"redisConverter":                        "DataRedisRepositoriesRegistrar",
			"redisCustomConversions":                "DataRedisRepositoriesRegistrar",
			"redisIndexConfiguration#0":             "DataRedisRepositoriesRegistrar",
			"redisKeyValueAdapter":                  "DataRedisRepositoriesRegistrar",
			"redisKeyValueTemplate":                 "DataRedisRepositoriesRegistrar",
			"redisKeyspaceConfiguration#0":          "DataRedisRepositoriesRegistrar",
			"redisMappingConfiguration#0":           "DataRedisRepositoriesRegistrar",
			"redisReferenceResolver":                "DataRedisRepositoriesRegistrar",
		},
	},
}

// Every participant packs/participants.yaml models is checked against
// the beans Spring registered in the witness boots of the services at
// hand: what an entry says it contributes is what Spring registered,
// no more (no bean jago registers that Spring did not, every
// contributed bean of the type Spring gave it) and no fewer (no bean
// Spring registered that a guard denies, and nothing without a
// candidate but what unmodelled participants register). The counts
// are the measurement of docs/pilot/reitti-wiring.md.
func TestParticipantsAgainstWitness(t *testing.T) {
	parts, err := packs.LoadParticipants()
	if err != nil {
		t.Fatal(err)
	}
	for _, fx := range participantFixtures {
		t.Run(fx.name, func(t *testing.T) {
			app, err := appjar.Load(pilotJar(t, fx.jar), nil)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(fx.facts)
			if err != nil {
				t.Fatal(err)
			}
			f := &witness.Facts{}
			if err := json.Unmarshal(data, f); err != nil {
				t.Fatal(err)
			}
			rep, err := CompareCandidates(app, parts, f)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: %d candidates, Spring %d beans: both %d, jago only %d, denied by a jago guard %d, answered by the witness %d, no candidate %d",
				fx.name, rep.Candidates, rep.SpringBeans, rep.Both, len(rep.JagoOnly), len(rep.DeniedByJago), len(rep.Undecided), len(rep.NoCandidate))
			if len(rep.JagoOnly) > 0 {
				t.Errorf("registered by jago and not by Spring: %v", rep.JagoOnly)
			}
			if len(rep.DeniedByJago) > 0 {
				t.Errorf("registered by Spring and denied by a jago guard: %v", rep.DeniedByJago)
			}
			if len(rep.Undecided) > 0 {
				t.Errorf("guards answered by the witness although the static universe should decide them: %v", rep.Undecided)
			}
			if got, want := strings.Join(rep.NoCandidate, " "), strings.Join(sortedKeys(fx.noCandidate), " "); got != want {
				t.Errorf("registered by Spring with no candidate:\n got %s\nwant %s", got, want)
			}
			var unmodelled []string
			for _, p := range rep.Participants {
				if p.Modelled {
					continue
				}
				if p.Kind == "processor" {
					unmodelled = append(unmodelled, p.Bean)
				} else {
					unmodelled = append(unmodelled, p.Class)
				}
			}
			sort.Strings(unmodelled)
			if got, want := strings.Join(dedupeSorted(unmodelled), " "), strings.Join(sortedKeys(fx.unmodelled), " "); got != want {
				t.Errorf("unmodelled active participants:\n got %s\nwant %s", got, want)
			}
			// Each modelled contribution has the type Spring gave the bean.
			ix := &spring.Index{App: app, Participants: parts}
			u := ix.Candidates()
			traces, _, _, err := Probe(ix, u, FactsEnv{f}, f)
			if err != nil {
				t.Fatal(err)
			}
			checked := 0
			partial := map[string]string{}
			for _, tr := range traces {
				c := tr.Candidate
				_, fromImport := parts.Imports[c.Source]
				if !tr.Registered || (!fromImport && c.Source != "jago/context") {
					continue
				}
				b, ok := f.Beans[c.Name]
				if !ok {
					t.Errorf("%s (from %s) registered by jago, not by Spring", c.Name, c.Source)
					continue
				}
				st := strings.ReplaceAll(stripCGLIB(b.Type), ".", "/")
				if p := parts.Imports[c.Source]; p != nil && p.Residue != "" {
					partial[c.Name] = c.Source[strings.LastIndexByte(c.Source, '/')+1:]
					if st != c.Type {
						t.Errorf("partial model %s: Spring registered %s, want %s", c.Name, st, c.Type)
					}
				}
				if st != c.Type && st != "java/lang/Object" && !ix.IsA(st, c.Type) {
					t.Errorf("%s (from %s): Spring registered a %s, the model says %s", c.Name, c.Source, b.Type, c.Type)
				}
				checked++
			}
			if !maps.Equal(partial, fx.partial) {
				t.Errorf("partial contributions %v, want %v", partial, fx.partial)
			}
			if checked == 0 {
				t.Error("no modelled contribution was checked")
			}
			t.Log(fmt.Sprintf("%d modelled contributions checked against the witness", checked))
		})
	}
}

// TestRedisRepositoriesDisabled boots the same pilot jar with just one
// property changed. The negative control must lose the importing class
// and the infrastructure, and retain every other definition.
func TestRedisRepositoriesDisabled(t *testing.T) {
	if os.Getenv("JAGO_REDIS_CONTROL") != "1" {
		t.Skip("cv reitti-registrar supplies the census inputs, JDK 25 and containers")
	}
	var fx participantFixture
	for _, fixture := range participantFixtures {
		if fixture.name == "reitti" {
			fx = fixture
		}
	}
	read := func(path string) *witness.Facts {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var f witness.Facts
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		return &f
	}
	on := read(fx.facts)
	jar := pilotJar(t, fx.jar)
	if hash, err := witness.JarSHA256(jar); err != nil || hash != on.JarSHA256 {
		t.Fatalf("pilot jar %s differs from recording %s: %v", hash, on.JarSHA256, err)
	}
	out := filepath.Join(t.TempDir(), "redis-off.json")
	cmd := child.Command("/bin/bash", "../../pilots/reitti/witness.sh", "--redis-off", out)
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("control boot: %v\n%s", err, log)
	}
	off := read(out)
	if off.JarSHA256 != on.JarSHA256 || off.Config != "redis-off" || off.Properties["spring.data.redis.repositories.enabled"] != "false" {
		t.Fatal("wrong jar or control configuration")
	}
	const importer = "org.springframework.boot.data.redis.autoconfigure.DataRedisRepositoriesAutoConfiguration"
	for name := range on.Beans {
		_, absent := fx.partial[name]
		_, present := off.Beans[name]
		if present == (absent || name == importer) {
			t.Errorf("unexpected control registration for %s: present=%t", name, present)
		}
	}
	for name := range off.Beans {
		if _, ok := on.Beans[name]; !ok {
			t.Errorf("control added %s", name)
		}
	}
	app, err := appjar.Load(jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	parts, err := packs.LoadParticipants()
	if err != nil {
		t.Fatal(err)
	}
	rep, err := CompareCandidates(app, parts, off)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rep.Participants {
		if strings.HasSuffix(p.Class, "/DataRedisRepositoriesRegistrar") {
			t.Error("registrar active with repositories disabled")
		}
	}
	if rep.Both != len(off.Beans) || len(rep.JagoOnly)+len(rep.Undecided)+len(rep.NoCandidate)+len(rep.DeniedByJago) != 0 {
		t.Errorf("jago only %v, undecided %v, missing %v, denied %v", rep.JagoOnly, rep.Undecided, rep.NoCandidate, rep.DeniedByJago)
	}
	t.Logf("default %d, disabled %d, agreed %d", len(on.Beans), len(off.Beans), rep.Both)
}

// web_handlers_covered excuses an annotated controller, or an
// interface only controllers implement, and nothing else: an annotated
// bean that is not a handler still makes the processor a question
// (🎯T29.1: methodValidationPostProcessor on petclinic's @Validated
// OpenAPI interfaces).
func TestWebHandlersCoveredExcusesOnlyHandlers(t *testing.T) {
	parts, err := packs.LoadParticipants()
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(pilotJar(t, "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ix := &spring.Index{App: app, Participants: parts}
	reach := func(covered bool, annotations ...string) string {
		return processorReach(ix, &packs.Processor{UnlessAppAnnotated: annotations, WebHandlersCovered: covered})
	}
	const (
		restController = "org/springframework/web/bind/annotation/RestController"
		configuration  = "org/springframework/context/annotation/Configuration"
		validated      = "org/springframework/validation/annotation/Validated"
	)
	if got := reach(false, restController); !strings.Contains(got, "is annotated @RestController") {
		t.Errorf("without web_handlers_covered a controller counts: %q", got)
	}
	if got := reach(true, restController); got != "" {
		t.Errorf("with web_handlers_covered a controller counts: %q", got)
	}
	if got := reach(true, configuration); !strings.Contains(got, "is annotated @Configuration") {
		t.Errorf("a @Configuration class is not a handler and must count: %q", got)
	}
	if got := reach(true, validated); got != "" {
		t.Errorf("petclinic's @Validated interfaces are the controllers' own: %q", got)
	}
	if got := reach(false, validated); !strings.Contains(got, "@Validated") {
		t.Errorf("without web_handlers_covered the @Validated interface counts: %q", got)
	}
}
