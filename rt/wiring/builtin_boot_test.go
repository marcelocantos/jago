// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"strings"
	"testing"
)

// Recorded from spring-boot 3.5.16 and spring-boot-autoconfigure 3.5.16
// (javap of OnCloudPlatformCondition, CloudPlatform.isActive and each
// enum isDetected, and the two DispatcherServletAutoConfiguration
// conditions). FACT's witness is the empty-environment row: Cloud
// Foundry "did not find CLOUD_FOUNDRY", and both dispatcher conditions
// match because no servlet bean is registered yet.

const (
	classOnCloudPlatform       = "org/springframework/boot/autoconfigure/condition/OnCloudPlatformCondition"
	classOnDefaultServlet      = "org/springframework/boot/autoconfigure/web/servlet/DispatcherServletAutoConfiguration$DefaultDispatcherServletCondition"
	classOnServletRegistration = "org/springframework/boot/autoconfigure/web/servlet/DispatcherServletAutoConfiguration$DispatcherServletRegistrationCondition"
)

func TestCloudFoundryAbsentMatchesTheWitness(t *testing.T) {
	ok, err := cloudPlatform(t, nil, "CLOUD_FOUNDRY")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("no cloud-platform and no VCAP is not CLOUD_FOUNDRY; the witness says did not find CLOUD_FOUNDRY")
	}
}

func TestCloudFoundryDetectedByVCAPWhenPlatformUnset(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{"VCAP_APPLICATION": ""}, "CLOUD_FOUNDRY")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("VCAP_APPLICATION present and spring.main.cloud-platform absent is CLOUD_FOUNDRY")
	}
	ok, err = cloudPlatform(t, map[string]string{"VCAP_SERVICES": "x"}, "CLOUD_FOUNDRY")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("VCAP_SERVICES present and spring.main.cloud-platform absent is CLOUD_FOUNDRY")
	}
}

func TestCloudFoundryIgnoredWhenAnotherPlatformIsNamed(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{
		"spring.main.cloud-platform": "KUBERNETES",
		"VCAP_APPLICATION":           "1",
		"VCAP_SERVICES":              "1",
	}, "CLOUD_FOUNDRY")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a set spring.main.cloud-platform skips isDetected; VCAP must not make CLOUD_FOUNDRY active")
	}
}

func TestCloudFoundryEnforcedByThePropertyIgnoresCase(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{"spring.main.cloud-platform": "cloud_foundry"}, "CLOUD_FOUNDRY")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("isEnforced is name equalsIgnoreCase the property, with no VCAP required")
	}
}

func TestKubernetesDetectionIsRefusedByName(t *testing.T) {
	// isDetected for KUBERNETES reads the systemEnvironment property
	// source, not Environment.containsProperty. A Get of
	// KUBERNETES_SERVICE_HOST is not that check.
	_, err := cloudPlatform(t, map[string]string{
		"KUBERNETES_SERVICE_HOST": "10.0.0.1",
		"KUBERNETES_SERVICE_PORT": "443",
	}, "KUBERNETES")
	if err == nil || !strings.Contains(err.Error(), "KUBERNETES") {
		t.Fatalf("KUBERNETES detection must be refused by name, got %v", err)
	}
}

func TestKubernetesEnforcedByThePropertyDoesNotDetect(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{"spring.main.cloud-platform": "kubernetes"}, "KUBERNETES")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("isEnforced returns before isDetected; a named kubernetes platform is active")
	}
}

func TestUnknownCloudPlatformIsRefusedByName(t *testing.T) {
	_, err := cloudPlatform(t, nil, "NOT_A_PLATFORM")
	if err == nil || !strings.Contains(err.Error(), "NOT_A_PLATFORM") {
		t.Fatalf("an unrecorded platform value must be refused by name, got %v", err)
	}
}

func TestHerokuDetectedByDyno(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{"DYNO": "web.1"}, "HEROKU")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("HEROKU isDetected is containsProperty DYNO")
	}
	ok, err = cloudPlatform(t, nil, "HEROKU")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("HEROKU is not detected when DYNO is absent")
	}
}

func TestSapAndNomadUseTheirRecordedVariables(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{"HC_LANDSCAPE": "prod"}, "SAP")
	if err != nil || !ok {
		t.Fatalf("SAP isDetected is HC_LANDSCAPE, got %v %v", ok, err)
	}
	ok, err = cloudPlatform(t, map[string]string{"NOMAD_ALLOC_ID": "a"}, "NOMAD")
	if err != nil || !ok {
		t.Fatalf("NOMAD isDetected is NOMAD_ALLOC_ID, got %v %v", ok, err)
	}
}

func TestEmptyCloudPlatformPropertySkipsDetection(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{
		"spring.main.cloud-platform": "",
		"VCAP_APPLICATION":           "1",
	}, "CLOUD_FOUNDRY")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a present empty property is not null, so isDetected does not run")
	}
}

func TestNoneIsNeverDetected(t *testing.T) {
	ok, err := cloudPlatform(t, map[string]string{"VCAP_APPLICATION": "1", "DYNO": "web.1"}, "NONE")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("NONE.isDetected returns false; other platforms' variables do not activate it")
	}
	ok, err = cloudPlatform(t, map[string]string{"spring.main.cloud-platform": "none"}, "NONE")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NONE is active only when the property names it")
	}
}

func TestAzureRequiresEveryWebsiteVariable(t *testing.T) {
	partial := map[string]string{
		"WEBSITE_SITE_NAME":      "a",
		"WEBSITE_INSTANCE_ID":    "b",
		"WEBSITE_RESOURCE_GROUP": "c",
	}
	ok, err := cloudPlatform(t, partial, "AZURE_APP_SERVICE")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("AZURE isDetected is allMatch; three of the four variables is not enough")
	}
	partial["WEBSITE_SKU"] = "d"
	ok, err = cloudPlatform(t, partial, "AZURE_APP_SERVICE")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("AZURE is detected when all four WEBSITE_ variables are present")
	}
}

func TestDefaultDispatcherMatchesWhenNoneIsRegistered(t *testing.T) {
	if !customHolds(t, classOnDefaultServlet, nil, nil, nil) {
		t.Fatal("the witness matches: did not find dispatcher servlet beans")
	}
}

func TestDefaultDispatcherRejectsTheNamedServlet(t *testing.T) {
	prior := []*Candidate{cand("dispatcherServlet", dispatcherServletType)}
	if customHolds(t, classOnDefaultServlet, nil, nil, prior) {
		t.Fatal("a registered dispatcherServlet of type DispatcherServlet is no match")
	}
}

func TestDefaultDispatcherRejectsAWrongTypeWithThatName(t *testing.T) {
	prior := []*Candidate{cand("dispatcherServlet", "x/NotAServlet")}
	if customHolds(t, classOnDefaultServlet, nil, nil, prior) {
		t.Fatal("containsBean(dispatcherServlet) of another type is no match")
	}
}

func TestDefaultDispatcherAllowsAServletUnderAnotherName(t *testing.T) {
	prior := []*Candidate{cand("otherServlet", dispatcherServletType)}
	if !customHolds(t, classOnDefaultServlet, nil, nil, prior) {
		t.Fatal("other DispatcherServlet beans, none named dispatcherServlet, still match")
	}
}

func TestDefaultDispatcherIgnoresAServletRegisteredLater(t *testing.T) {
	// The condition sees beans registered before it. One that appears
	// later in the candidate list has not been registered yet.
	later := cand("dispatcherServlet", dispatcherServletType)
	ctx := &Context{Env: mapEnv{}, Conditions: Builtin()}
	traces, err := ctx.Evaluate([]*Candidate{
		cand("subject", "x/Subject", Guard{Kind: Custom, Class: classOnDefaultServlet}),
		later,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !traces[0].Registered {
		t.Fatal("a dispatcherServlet later in the list is not visible yet, so the condition matches")
	}
}

func TestServletRegistrationMatchesWhenNoneIsRegistered(t *testing.T) {
	if !customHolds(t, classOnServletRegistration, nil, nil, nil) {
		t.Fatal("the witness matches: did not find servlet registration bean")
	}
}

func TestServletRegistrationRejectsTheNamedRegistration(t *testing.T) {
	prior := []*Candidate{
		cand("dispatcherServlet", dispatcherServletType),
		cand("dispatcherServletRegistration", servletRegistrationType),
	}
	if customHolds(t, classOnServletRegistration, nil, nil, prior) {
		t.Fatal("a ServletRegistrationBean named dispatcherServletRegistration is no match")
	}
}

func TestServletRegistrationRejectsAWrongTypeWithThatName(t *testing.T) {
	prior := []*Candidate{
		cand("dispatcherServlet", dispatcherServletType),
		cand("dispatcherServletRegistration", "x/NotARegistration"),
	}
	if customHolds(t, classOnServletRegistration, nil, nil, prior) {
		t.Fatal("containsBean(dispatcherServletRegistration) of another type is no match")
	}
}

func TestServletRegistrationRejectsWhenTheServletNameIsTheWrongType(t *testing.T) {
	prior := []*Candidate{cand("dispatcherServlet", "x/NotAServlet")}
	if customHolds(t, classOnServletRegistration, nil, nil, prior) {
		t.Fatal("checkDefaultDispatcherName fails when dispatcherServlet exists and is not a DispatcherServlet")
	}
}

func TestServletRegistrationAllowsAnotherRegistrationName(t *testing.T) {
	prior := []*Candidate{
		cand("dispatcherServlet", dispatcherServletType),
		cand("otherRegistration", servletRegistrationType),
	}
	if !customHolds(t, classOnServletRegistration, nil, nil, prior) {
		t.Fatal("other servlet registrations, none named dispatcherServletRegistration, still match")
	}
}

func TestServletRegistrationMatchesWhenTheServletBeanIsAbsent(t *testing.T) {
	// checkDefaultDispatcherName matches immediately when the name is
	// absent, then the registration check still runs.
	if !customHolds(t, classOnServletRegistration, nil, nil, nil) {
		t.Fatal("no dispatcherServlet bean still reaches the registration check, which matches")
	}
}

func cloudPlatform(t *testing.T, props map[string]string, value string) (bool, error) {
	t.Helper()
	f := Builtin()[classOnCloudPlatform]
	if f == nil {
		t.Fatalf("Builtin has no %s", classOnCloudPlatform)
	}
	ctx := &Context{Env: mapEnv{props: props}}
	return f(ctx, &Guard{Kind: Custom, Class: classOnCloudPlatform, Attrs: map[string]string{"value": value}})
}

func customHolds(t *testing.T, class string, props map[string]string, attrs map[string]string, prior []*Candidate) bool {
	t.Helper()
	if Builtin()[class] == nil {
		t.Fatalf("Builtin has no %s", class)
	}
	ctx := &Context{Env: mapEnv{props: props}, Conditions: Builtin()}
	subject := cand("subject", "x/Subject", Guard{Kind: Custom, Class: class, Attrs: attrs})
	all := append(append([]*Candidate{}, prior...), subject)
	traces, err := ctx.Evaluate(all)
	if err != nil {
		t.Fatal(err)
	}
	return traces[len(traces)-1].Registered
}
