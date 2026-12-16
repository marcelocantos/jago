// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

// TestConsumerBodyChangesTheFingerprint is the maintainer's check, for
// the consumers this compiler claims to model: construction and
// @PostConstruct, a @Bean init method, request binding, response
// serialisation of a public field and of a generic field's type
// argument, and an inherited implementation.
// Two compiles differ by one token in the body the handler itself does
// not call. A closed operation whose fingerprint ignores that body is
// the failure where the closure says "closed" and the response can
// still change.
//
// What this does not automate: framework and JDK bytecode that is not
// in the application jar, Jackson's own internals, and any consumer
// the compiler does not know about. A sixth shape is still the
// maintainer's HTTP experiment.
func TestConsumerBodyChangesTheFingerprint(t *testing.T) {
	javac := javacPath(t)
	stubDir := t.TempDir()
	compile(t, javac, stubDir, "", map[string]string{
		"jakarta/annotation/PostConstruct.java": `package jakarta.annotation;
			import java.lang.annotation.*;
			@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.METHOD)
			public @interface PostConstruct {}`,
		"org/springframework/context/annotation/Bean.java": `package org.springframework.context.annotation;
			import java.lang.annotation.*;
			@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.METHOD)
			public @interface Bean {
				String initMethod() default "";
				String destroyMethod() default "(inferred)";
			}`,
	})
	stubJar := zipClasses(t, stubDir)

	type variant struct {
		pkg    string
		token  string
		method string // class.Name+descriptor of the body that must be counted
		op     string // the handler's name+descriptor
	}
	// store: the controller only stores Dep. ready() still runs.
	// init: start() is @Bean(initMethod), not a call from search.
	// ign: search ignores its Input argument; binding still builds it.
	// echo: Envelope.detail is public and has no getter on Envelope.
	// disp: Child inherits Parent.lookup; Parent does not implement Lookup.
	sources := map[string]string{}
	var cases []variant
	for _, v := range []struct {
		id, token string
	}{{"1", "alpha"}, {"2", "beta"}} {
		sources["store"+v.id+"/Api.java"] = `
			package store` + v.id + `;
			class Dep {
				static String mark;
				@jakarta.annotation.PostConstruct void ready() { mark = "` + v.token + `"; }
			}
			class Api {
				private final Dep dep;
				Api(Dep dep) { this.dep = dep; }
				Object search() { return null; }
			}`
		sources["init"+v.id+"/Api.java"] = `
			package init` + v.id + `;
			class Worker {
				static String mark;
				public void start() { mark = "` + v.token + `"; }
				Object read() { return mark; }
			}
			class Factory {
				@org.springframework.context.annotation.Bean(initMethod="start")
				Worker worker() { return new Worker(); }
			}
			class Api {
				private final Worker worker;
				Api(Worker worker) { this.worker = worker; }
				Object search() { return worker.read(); }
			}`
		sources["ign"+v.id+"/Api.java"] = `
			package ign` + v.id + `;
			class Input {
				static String mark;
				Input() { mark = "` + v.token + `"; }
			}
			class Api {
				Object search(Input body) { return null; }
			}`
		sources["echo"+v.id+"/Api.java"] = `
			package echo` + v.id + `;
			class Detail {
				public String getValue() { return "` + v.token + `"; }
			}
			class Envelope {
				public Detail detail;
			}
			class Api {
				Envelope search() { return new Envelope(); }
			}`
		sources["disp"+v.id+"/Api.java"] = `
			package disp` + v.id + `;
			interface Lookup { Object lookup(); }
			class Parent {
				public Object lookup() { return "` + v.token + `"; }
			}
			class Child extends Parent implements Lookup {}
			class Api {
				private final Lookup lookup;
				Api(Lookup lookup) { this.lookup = lookup; }
				Object search() { return lookup.lookup(); }
			}`
		// gen: Detail is only a type argument of a public List field.
		sources["gen"+v.id+"/Api.java"] = `
			package gen` + v.id + `;
			class Detail {
				public String getValue() { return "` + v.token + `"; }
			}
			class Box {
				public java.util.List<Detail> details;
			}
			class Api {
				Box search() { return new Box(); }
			}`
		cases = append(cases,
			variant{"store" + v.id, v.token, "store" + v.id + "/Dep.ready()V", "search()Ljava/lang/Object;"},
			variant{"init" + v.id, v.token, "init" + v.id + "/Worker.start()V", "search()Ljava/lang/Object;"},
			variant{"ign" + v.id, v.token, "ign" + v.id + "/Input.<init>()V", "search(Lign" + v.id + "/Input;)Ljava/lang/Object;"},
			variant{"echo" + v.id, v.token, "echo" + v.id + "/Detail.getValue()Ljava/lang/String;", "search()Lecho" + v.id + "/Envelope;"},
			variant{"disp" + v.id, v.token, "disp" + v.id + "/Parent.lookup()Ljava/lang/Object;", "search()Ljava/lang/Object;"},
			variant{"gen" + v.id, v.token, "gen" + v.id + "/Detail.getValue()Ljava/lang/String;", "search()Lgen" + v.id + "/Box;"},
		)
	}

	appDir := t.TempDir()
	compile(t, javac, appDir, stubDir, sources)
	app, err := appjar.Load(appDir, []string{stubJar})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	an := New(app, cat, model)

	type got struct {
		fp    string
		close bool
	}
	seen := map[string]got{}
	for _, c := range cases {
		class := c.pkg + "/Api"
		r := an.Analyze(spring.Operation{
			Name: "GET /" + c.pkg, Kind: "http", Class: class, Method: c.op,
		})
		if !containsMethod(r, c.method) {
			t.Errorf("%s omitted %s (closes=%v)\n%s", c.pkg, c.method, r.Closes, formatBlockers(r))
		}
		kind := strings.TrimRight(c.pkg, "12")
		prev, ok := seen[kind]
		if !ok {
			seen[kind] = got{r.Fingerprint, r.Closes}
			continue
		}
		if prev.close && r.Closes && prev.fp == r.Fingerprint {
			t.Errorf("%s closed both ways with one fingerprint; %s does not count", kind, c.method)
		}
		if prev.fp == r.Fingerprint {
			t.Errorf("%s fingerprint ignored the change in %s", kind, c.method)
		}
	}
}

func containsMethod(r *Result, name string) bool {
	for _, m := range r.Methods {
		if m == name {
			return true
		}
	}
	return false
}
