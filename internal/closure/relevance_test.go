// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"archive/zip"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

// The container builds every constructor parameter and runs lifecycle
// on it, so a dependency the handler only stores is still a use. A
// field that is never injected, never read and never a binding or
// serialisation root is not. A dependency the handler reaches, a
// lifecycle method reaches, or a body that did not decode, stays a
// refusal.
func TestUnreadDependencyIsNotAUse(t *testing.T) {
	javac := javacPath(t)
	stubDir := t.TempDir()
	compile(t, javac, stubDir, "", map[string]string{
		"org/springframework/cloud/openfeign/FeignClient.java": `package org.springframework.cloud.openfeign;
			import java.lang.annotation.*;
			@Retention(RetentionPolicy.RUNTIME) @Target({ElementType.TYPE, ElementType.METHOD, ElementType.FIELD})
			public @interface FeignClient {}`,
		"org/springframework/data/jpa/repository/JpaRepository.java": `package org.springframework.data.jpa.repository;
			public interface JpaRepository<T, ID> {}`,
		"jakarta/annotation/PostConstruct.java": `package jakarta.annotation;
			import java.lang.annotation.*;
			@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.METHOD)
			public @interface PostConstruct {}`,
		"org/springframework/beans/factory/annotation/Autowired.java": `package org.springframework.beans.factory.annotation;
			import java.lang.annotation.*;
			@Retention(RetentionPolicy.RUNTIME) @Target({ElementType.METHOD, ElementType.FIELD, ElementType.CONSTRUCTOR})
			public @interface Autowired {}`,
		"org/springframework/beans/factory/InitializingBean.java": `package org.springframework.beans.factory;
			public interface InitializingBean { void afterPropertiesSet(); }`,
	})
	stubJar := zipClasses(t, stubDir)

	// Each package is one handler. Remote is the dependency the handler
	// must not reach unless the case says it does; Repo is the read.
	head := func(pkg string) string {
		return `package ` + pkg + `;
			@org.springframework.cloud.openfeign.FeignClient
			interface Remote { String fetch(); }
			class Item {}
			interface Repo extends org.springframework.data.jpa.repository.JpaRepository<Item, Integer> {
				java.util.List<Item> findByName(String name);
			}
			`
	}
	api := func(pkg, call string) string {
		return head(pkg) + `
			class Work {
				private final Remote remote;
				private final Repo repo;
				Work(Remote remote, Repo repo) { this.remote = remote; this.repo = repo; }
				Object search(String prefix) { ` + call + ` }
				Object other() { return remote.fetch(); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`
	}
	appDir := t.TempDir()
	compile(t, javac, appDir, stubDir, map[string]string{
		"pure/Api.java":    api("pure", "return repo.findByName(prefix);"),
		"stream/Api.java":  api("stream", "return repo.findByName(prefix).stream().map(Item::toString).collect(java.util.stream.Collectors.toList());"),
		"sibling/Api.java": api("sibling", "return repo.findByName(prefix);"),
		"calls/Api.java": head("calls") + `
			class Work {
				private final Remote remote;
				private final Repo repo;
				Work(Remote remote, Repo repo) { this.remote = remote; this.repo = repo; }
				Object search(String prefix) { return other(); }
				Object other() { return remote.fetch(); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"ctor/Api.java": head("ctor") + `
			class Work {
				private final Repo repo;
				Work(Remote remote, Repo repo) { remote.fetch(); this.repo = repo; }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"drop/Api.java": head("drop") + `
			class Work {
				private final Repo repo;
				Work(Remote unused, Repo repo) { this.repo = repo; }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"branch/Api.java": head("branch") + `
			class Work {
				private final Remote remote;
				private final Repo repo;
				Work(Remote remote, Repo repo) {
					if (remote == null) throw new IllegalArgumentException();
					this.remote = remote;
					this.repo = repo;
				}
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"post/Api.java": head("post") + `
			class Work {
				private final Remote remote;
				private final Repo repo;
				Work(Remote remote, Repo repo) { this.remote = remote; this.repo = repo; }
				@jakarta.annotation.PostConstruct void start() { remote.fetch(); }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"initbean/Api.java": head("initbean") + `
			class Work implements org.springframework.beans.factory.InitializingBean {
				private final Remote remote;
				private final Repo repo;
				Work(Remote remote, Repo repo) { this.remote = remote; this.repo = repo; }
				public void afterPropertiesSet() { remote.fetch(); }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"inject/Api.java": head("inject") + `
			class Work {
				private Remote remote;
				private final Repo repo;
				Work(Repo repo) { this.repo = repo; }
				@org.springframework.beans.factory.annotation.Autowired
				void setRemote(Remote remote) { this.remote = remote; }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"injectuse/Api.java": head("injectuse") + `
			class Work {
				private final Repo repo;
				Work(Repo repo) { this.repo = repo; }
				@org.springframework.beans.factory.annotation.Autowired
				void setRemote(Remote remote) { remote.fetch(); }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"chain/Api.java": head("chain") + `
			class Work {
				private final Remote remote;
				private final Repo repo;
				Work(Remote remote, Repo repo) { this.remote = remote; this.repo = repo; touch(); }
				private void touch() { remote.fetch(); }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"virt/Api.java": `
			package virt;
			@org.springframework.cloud.openfeign.FeignClient
			interface Remote { String fetch(); }
			class Base { Object search(String prefix) { return null; } }
			class Sub extends Base {
				private final Remote remote;
				Sub(Remote remote) { this.remote = remote; }
				Object search(String prefix) { return remote.fetch(); }
			}
			class Api {
				private final Base work;
				Api(Base work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
		"idle/Api.java": head("idle") + `
			class Work {
				private Remote remote;
				private final Repo repo;
				Work(Repo repo) { this.repo = repo; }
				Object search(String prefix) { return repo.findByName(prefix); }
			}
			class Api {
				private final Work work;
				Api(Work work) { this.work = work; }
				Object search(String prefix) { return work.search(prefix); }
			}`,
	})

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

	repo := func(pkg string) {
		t.Helper()
		r := analyzeSearch(an, pkg)
		if hasBlocker(r, "org/springframework/cloud/openfeign/FeignClient") {
			t.Fatalf("%s reached Feign: %s", pkg, formatBlockers(r))
		}
		if r.First == nil || r.First.Name != "org/springframework/data/jpa/repository/JpaRepository" || r.First.Where.Class != pkg+"/Repo" {
			t.Fatalf("%s first = %+v, want JpaRepository at %s/Repo\n%s", pkg, r.First, pkg, formatBlockers(r))
		}
	}
	repo("idle")

	for _, pkg := range []string{"pure", "stream", "sibling", "drop", "inject", "calls", "ctor", "branch", "post", "initbean", "injectuse", "chain", "virt"} {
		r := analyzeSearch(an, pkg)
		if !hasBlocker(r, "org/springframework/cloud/openfeign/FeignClient") {
			t.Fatalf("%s dropped a Feign client the container builds\n%s", pkg, formatBlockers(r))
		}
	}

	// A constructor whose body did not decode can hide a field read.
	// SlotEffects is left nil with it: the closure does not consult
	// that proof when deciding which descriptor types run.
	init := findMethod(t, app, "idle/Work", "<init>")
	savedErr, savedSlots := init.Code.Err, init.Code.SlotEffects
	init.Code.Err = errors.New("truncated")
	init.Code.SlotEffects = nil
	r := analyzeSearch(an, "idle")
	init.Code.Err, init.Code.SlotEffects = savedErr, savedSlots
	if !hasBlocker(r, "org/springframework/cloud/openfeign/FeignClient") {
		t.Fatalf("undecoded constructor dropped Feign\n%s", formatBlockers(r))
	}
}

func analyzeSearch(an *Analysis, pkg string) *Result {
	return an.Analyze(spring.Operation{
		Name:   "GET /" + pkg,
		Kind:   "http",
		Class:  pkg + "/Api",
		Method: "search(Ljava/lang/String;)Ljava/lang/Object;",
	})
}

func hasBlocker(r *Result, name string) bool {
	for _, b := range r.Blockers {
		if b.Name == name {
			return true
		}
	}
	return false
}

func formatBlockers(r *Result) string {
	var b strings.Builder
	for _, x := range r.Blockers {
		b.WriteString(x.Kind + " " + x.Name + " at " + x.Where.Class + " " + x.Where.Member + "\n")
	}
	return b.String()
}

func findMethod(t *testing.T, app *appjar.App, class, name string) *classfile.Member {
	t.Helper()
	for _, m := range app.Classes[class].Class.Methods {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no %s.%s", class, name)
	return nil
}

func javacPath(t *testing.T) string {
	t.Helper()
	javac := "javac"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		javac = filepath.Join(home, "bin", "javac")
	} else if out, err := exec.Command("/usr/libexec/java_home", "-v", "21").Output(); err == nil {
		javac = filepath.Join(strings.TrimSpace(string(out)), "bin", "javac")
	}
	return javac
}

func compile(t *testing.T, javac, out, classpath string, sources map[string]string) {
	t.Helper()
	src := t.TempDir()
	var files []string
	for name, body := range sources {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	args := []string{"-d", out, "--release", "17", "-implicit:class"}
	if classpath != "" {
		args = append(args, "-cp", classpath)
	}
	args = append(args, files...)
	if msg, err := exec.Command(javac, args...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, msg)
	}
}

func zipClasses(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stubs.jar")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".class") {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		wr, err := w.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		_, err = wr.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}
