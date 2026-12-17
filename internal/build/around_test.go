// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"archive/zip"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/spring"
)

func strAnn(typ, name, v string) *classfile.Annotation {
	return &classfile.Annotation{
		Type:    "L" + typ + ";",
		Visible: true,
		Elements: []classfile.Element{{
			Name:  name,
			Value: classfile.ElementValue{Tag: 's', Const: v},
		}},
	}
}

func TestFindAroundsBindsRoleAndSkipsWelcome(t *testing.T) {
	const (
		roleType = "app/Role"
		aspect   = "app/Guard"
		root     = "app/Root"
		admin    = "app/Admin"
	)
	roleClass := &classfile.Class{
		Name:   roleType,
		Access: classfile.AccPublic | classfile.AccInterface | classfile.AccAbstract | classfile.AccAnnotation,
	}
	aspectClass := &classfile.Class{
		Name:        aspect,
		Access:      classfile.AccPublic,
		Annotations: []*classfile.Annotation{strAnn("org/aspectj/lang/annotation/Aspect", "", "")},
		Methods: []*classfile.Member{{
			Name:        "ensureRole",
			Descriptor:  "(Lorg/aspectj/lang/ProceedingJoinPoint;Lapp/Role;)Ljava/lang/Object;",
			Access:      classfile.AccPublic,
			Annotations: []*classfile.Annotation{strAnn(annAround, "value", "@annotation(annotation)")},
			ParamNames:  []string{"joinPoint", "annotation"},
		}},
	}
	aspectClass.Annotations[0].Elements = nil
	welcome := &classfile.Member{Name: "welcome", Descriptor: "()Ljava/lang/Object;", Access: classfile.AccPublic}
	secured := &classfile.Member{
		Name:       "regions",
		Descriptor: "()Ljava/lang/Object;",
		Access:     classfile.AccPublic,
		Annotations: []*classfile.Annotation{{
			Type:    "Lapp/Role;",
			Visible: true,
			Elements: []classfile.Element{{
				Name: "value",
				Value: classfile.ElementValue{Tag: '[', Array: []classfile.ElementValue{
					{Tag: 's', Const: "fact-admin"},
				}},
			}},
		}},
	}
	rootClass := &classfile.Class{
		Name:        root,
		Access:      classfile.AccPublic,
		Methods:     []*classfile.Member{welcome},
		Annotations: []*classfile.Annotation{strAnn("io/github/resilience4j/ratelimiter/annotation/RateLimiter", "name", "default")},
	}
	adminClass := &classfile.Class{Name: admin, Access: classfile.AccPublic, Methods: []*classfile.Member{secured}}
	ix := &spring.Index{App: &appjar.App{Classes: map[string]*appjar.Entry{
		roleType: {Class: roleClass, Origin: appjar.OriginApp},
		aspect:   {Class: aspectClass, Origin: appjar.OriginApp},
		root:     {Class: rootClass, Origin: appjar.OriginApp},
		admin:    {Class: adminClass, Origin: appjar.OriginApp},
	}}}
	arounds, err := findArounds(ix)
	if err != nil {
		t.Fatal(err)
	}
	if len(arounds) != 1 || arounds[0].AnnType != roleType || arounds[0].Param != "annotation" || arounds[0].Aspect != aspect {
		t.Fatalf("%+v", arounds)
	}
	got := advisedIn(ix, []string{
		root + ".welcome()Ljava/lang/Object;",
		admin + ".regions()Ljava/lang/Object;",
	}, false, arounds)
	if len(got) != 1 || got[0].Key != admin+".regions()Ljava/lang/Object;" || got[0].Around == nil {
		t.Fatalf("welcome was advised or regions was not: %+v", got)
	}
	if got[0].Around.Refused != "" || !reflect.DeepEqual(got[0].Around.Values, []string{"fact-admin"}) {
		t.Fatalf("binding %+v", got[0].Around)
	}
	// The seeded fault: pass no advices. regions is then not advised,
	// which is a skipped role check.
	if skipped := advisedIn(ix, []string{admin + ".regions()Ljava/lang/Object;"}, false, nil); len(skipped) != 0 {
		t.Fatalf("regions stayed advised with no advice: %+v", skipped)
	}
	limiter, apply, refused := gen.RateLimitName(ix.ClassAnnotations(root), nil)
	if limiter != "default" || !apply || refused != "" {
		t.Fatalf("root limiter %q apply %v refused %q", limiter, apply, refused)
	}
	if off, applyOff, _ := gen.RateLimitName(nil, nil); off != "" || applyOff {
		t.Fatalf("dropping the class annotation still limited")
	}
}

func TestFindAroundsRefusesOtherAdvice(t *testing.T) {
	const aspect = "app/Guard"
	ix := &spring.Index{App: &appjar.App{Classes: map[string]*appjar.Entry{
		aspect: {Origin: appjar.OriginApp, Class: &classfile.Class{
			Name:        aspect,
			Access:      classfile.AccPublic,
			Annotations: []*classfile.Annotation{{Type: "Lorg/aspectj/lang/annotation/Aspect;", Visible: true}},
			Methods: []*classfile.Member{{
				Name:        "before",
				Descriptor:  "()V",
				Access:      classfile.AccPublic,
				Annotations: []*classfile.Annotation{strAnn(annBefore, "value", "execution(* *(..))")},
			}},
		}},
	}}}
	_, err := findArounds(ix)
	if err == nil || !strings.Contains(err.Error(), "@Before") {
		t.Fatalf("got %v", err)
	}
}

// factJar is the pinned fact-api build the pilot already has. The
// test fails, naming the path, when it is not there: the bytes are
// the recorded shape, and skipping them would hide a mismatch.
const factJar = "/Volumes/Storage/worktrees/jago-fact-record.dpzKTpv4/fact-api/build/libs/fact-api.jar"

func TestFactJarShellBytes(t *testing.T) {
	zr, err := zip.OpenReader(factJar)
	if err != nil {
		t.Fatalf("FACT jar %s: %v", factJar, err)
	}
	defer zr.Close()
	want := []string{
		"uk/gov/hmcts/dts/fact/controllers/RootController",
		"uk/gov/hmcts/dts/fact/config/security/RoleAspect",
		"uk/gov/hmcts/dts/fact/config/security/Role",
		"uk/gov/hmcts/dts/fact/controllers/admin/AdminServiceAreaController",
	}
	classes := map[string]*appjar.Entry{}
	for _, name := range want {
		data := factClass(t, zr, "BOOT-INF/classes/"+name+".class")
		c, err := classfile.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		classes[name] = &appjar.Entry{Class: c, Origin: appjar.OriginApp}
	}
	ix := &spring.Index{App: &appjar.App{Classes: classes}}
	arounds, err := findArounds(ix)
	if err != nil {
		t.Fatal(err)
	}
	if len(arounds) != 1 || arounds[0].Param != "annotation" || arounds[0].AnnType != "uk/gov/hmcts/dts/fact/config/security/Role" {
		t.Fatalf("FACT advice %+v", arounds)
	}
	root := classes["uk/gov/hmcts/dts/fact/controllers/RootController"].Class
	var welcome *classfile.Member
	for _, m := range root.Methods {
		if m.Name == "welcome" {
			welcome = m
		}
	}
	if welcome == nil {
		t.Fatal("RootController.welcome is not in the jar")
	}
	name, apply, refused := gen.RateLimitName(ix.ClassAnnotations(root.Name), ix.MethodAnnotations(root.Name, welcome))
	if name != "default" || !apply || refused != "" {
		t.Fatalf("GET / limiter: name %q apply %v refused %q", name, apply, refused)
	}
	if off, applyOff, _ := gen.RateLimitName(nil, ix.MethodAnnotations(root.Name, welcome)); off != "" || applyOff {
		t.Fatal("dropping RootController's class annotation still applied a limiter")
	}
	adminName := "uk/gov/hmcts/dts/fact/controllers/admin/AdminServiceAreaController"
	admin := classes[adminName].Class
	var secured []string
	for _, m := range admin.Methods {
		if m.Access&classfile.AccPublic == 0 || m.Name == "<init>" {
			continue
		}
		key := adminName + "." + m.Name + m.Descriptor
		got := advisedIn(ix, []string{key}, false, arounds)
		if len(got) == 1 && got[0].Around != nil && got[0].Around.Refused == "" && len(got[0].Around.Values) > 0 {
			secured = append(secured, m.Name)
		}
	}
	if len(secured) == 0 {
		t.Fatal("no AdminServiceAreaController method bound @Role; the role check would be skipped")
	}
	welcomeKey := root.Name + "." + welcome.Name + welcome.Descriptor
	if got := advisedIn(ix, []string{welcomeKey}, false, arounds); len(got) != 0 {
		t.Fatalf("GET / was advised: %+v", got)
	}
}

func factClass(t *testing.T, zr *zip.ReadCloser, path string) []byte {
	t.Helper()
	f, err := zr.Open(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	defer f.Close()
	buf, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return buf
}
