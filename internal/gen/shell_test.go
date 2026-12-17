// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"reflect"
	"testing"

	"github.com/marcelocantos/jago/internal/classfile"
)

func ann(typ string, els ...classfile.Element) *classfile.Annotation {
	return &classfile.Annotation{Type: "L" + typ + ";", Visible: true, Elements: els}
}

func strEl(name, v string) classfile.Element {
	return classfile.Element{Name: name, Value: classfile.ElementValue{Tag: 's', Const: v}}
}

func strsEl(name string, vs ...string) classfile.Element {
	arr := make([]classfile.ElementValue, len(vs))
	for i, v := range vs {
		arr[i] = classfile.ElementValue{Tag: 's', Const: v}
	}
	return classfile.Element{Name: name, Value: classfile.ElementValue{Tag: '[', Array: arr}}
}

func TestRateLimitNameClassLevel(t *testing.T) {
	class := []*classfile.Annotation{ann(annRateLimiter, strEl("name", "default"))}
	name, apply, refused := RateLimitName(class, nil)
	if name != "default" || !apply || refused != "" {
		t.Fatalf("class-level limiter: name %q apply %v refused %q", name, apply, refused)
	}
	// permits() is on the annotation and the aspect never reads it.
	withPermits := []*classfile.Annotation{ann(annRateLimiter,
		strEl("name", "default"),
		classfile.Element{Name: "permits", Value: classfile.ElementValue{Tag: 'I', Const: int32(2)}},
	)}
	name, apply, refused = RateLimitName(withPermits, nil)
	if name != "default" || !apply || refused != "" {
		t.Fatalf("permits changed the decision: name %q apply %v refused %q", name, apply, refused)
	}
}

// Dropping the class annotation is the seeded fault "flipped the
// limiter off". The handler then has no limiter.
func TestRateLimitNameDroppedClassIsOff(t *testing.T) {
	class := []*classfile.Annotation{ann(annRateLimiter, strEl("name", "default"))}
	on, applyOn, _ := RateLimitName(class, nil)
	off, applyOff, refused := RateLimitName(nil, nil)
	if on != "default" || !applyOn {
		t.Fatalf("the class annotation did not apply: %q %v", on, applyOn)
	}
	if off != "" || applyOff || refused != "" {
		t.Fatalf("dropping the class annotation still limited: name %q apply %v refused %q", off, applyOff, refused)
	}
}

func TestRateLimitNameRefusesUnrecordedShapes(t *testing.T) {
	class := ann(annRateLimiter, strEl("name", "default"))
	method := ann(annRateLimiter, strEl("name", "other"))
	_, apply, refused := RateLimitName([]*classfile.Annotation{class}, []*classfile.Annotation{method})
	if apply || refused == "" {
		t.Fatalf("both annotations were accepted: %q", refused)
	}
	_, apply, refused = RateLimitName([]*classfile.Annotation{ann(annRateLimiter, strEl("name", "#{bean}"))}, nil)
	if apply || refused == "" {
		t.Fatalf("a SpEL name was accepted: %q", refused)
	}
	_, apply, refused = RateLimitName([]*classfile.Annotation{ann(annRateLimiter, strEl("name", "default"), strEl("fallbackMethod", "other"))}, nil)
	if apply || refused == "" {
		t.Fatalf("fallbackMethod was accepted: %q", refused)
	}
	_, apply, refused = RateLimitName([]*classfile.Annotation{ann(annRateLimiter, strEl("name", "default"), strEl("configuration", "other"))}, nil)
	if apply || refused == "" {
		t.Fatalf("configuration was accepted: %q", refused)
	}
}

func TestParseAroundPointcutOnlyAnnotationBinding(t *testing.T) {
	param, refused, ok := ParseAroundPointcut(" @annotation(annotation) ")
	if !ok || param != "annotation" || refused != "" {
		t.Fatalf("recorded pointcut: param %q ok %v refused %q", param, ok, refused)
	}
	for _, pc := range []string{"", "@within(x)", "@annotation(a.b)", "execution(* *(..))", "@annotation(*)"} {
		if _, refused, ok = ParseAroundPointcut(pc); ok || refused == "" {
			t.Fatalf("pointcut %q was accepted (%q)", pc, refused)
		}
	}
}

const roleType = "uk/gov/hmcts/dts/fact/config/security/Role"

func TestBindAroundRoleAndTheSkippedCheck(t *testing.T) {
	advice := AroundAdvice{Aspect: "uk/gov/hmcts/dts/fact/config/security/RoleAspect", Method: "ensureRole(Lorg/aspectj/lang/ProceedingJoinPoint;L" + roleType + ";)Ljava/lang/Object;", Param: "annotation", AnnType: roleType}
	role := ann(roleType, strsEl("value", "fact-admin", "fact-viewer"))
	vals, bound, refused := BindAround(advice, []*classfile.Annotation{role})
	if !bound || refused != "" || !reflect.DeepEqual(vals, []string{"fact-admin", "fact-viewer"}) {
		t.Fatalf("bound %v vals %v refused %q", bound, vals, refused)
	}
	// A method with no @Role is not advised. Skipping the lookup is
	// the seeded fault: welcome would then be treated as secured, or
	// a secured method as open.
	if _, bound, refused = BindAround(advice, nil); bound || refused != "" {
		t.Fatalf("a method with no @Role was advised: bound %v refused %q", bound, refused)
	}
	extra := ann(roleType, strsEl("value", "fact-admin"), strEl("other", "x"))
	if _, bound, refused = BindAround(advice, []*classfile.Annotation{extra}); !bound || refused == "" {
		t.Fatalf("an unrecorded element was accepted: bound %v refused %q", bound, refused)
	}
}
