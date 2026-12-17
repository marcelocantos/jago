// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

// Shell-scope fixtures. Framework types are compiled onto the classpath
// and not loaded, so a use of one is a framework reference rather than
// kept code. The application classes are what the analysis sees.
const shellStubs = `
package org.springframework.stereotype;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface Component { String value() default ""; }
---
package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface ComponentScan { String[] basePackages() default {}; String[] value() default {}; }
---
package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface Bean { String[] value() default {}; }
---
package org.springframework.boot.autoconfigure;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface SpringBootApplication {}
---
package org.springframework.web.bind.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface GetMapping { String[] value() default {}; }
---
package org.springframework.boot.actuate.health;
public interface HealthIndicator { Object health(); }
---
package org.springframework.boot.autoconfigure.flyway;
public interface FlywayMigrationStrategy {}
---
package org.flywaydb.core;
public class Flyway {}
---
package org.springframework.web.client;
public class RestTemplate {}
---
package org.springframework.web.servlet.i18n;
public class AcceptHeaderLocaleResolver { public Object resolveLocale(Object request) { return null; } }
---
package io.github.resilience4j.ratelimiter.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface RateLimiter { String name() default ""; }
`

const shellApp = `
package sample;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.ComponentScan;
import org.springframework.stereotype.Component;
import org.springframework.web.bind.annotation.GetMapping;
import io.github.resilience4j.ratelimiter.annotation.RateLimiter;

@SpringBootApplication
@ComponentScan
public class App {}

@RateLimiter(name = "default")
@Component
class Api {
    @GetMapping("/")
    public String hello() { return "ok"; }
    public String usesFlyway() { new org.flywaydb.core.Flyway(); return "flyway"; }
    public String usesClient() { new org.springframework.web.client.RestTemplate(); return "client"; }
    public String reads(sample.Gate gate, sample.Missing missing) {
        return new sample.Guard().allow(gate) + new sample.Notes().text(missing);
    }
}

@interface Gate { String[] value(); }

class Guard {
    public String allow(Gate gate) { return gate.value()[0]; }
}

class Missing extends RuntimeException {
    Missing(String message) { super(message); }
}

class Notes {
    public String text(Missing missing) { return missing.getMessage(); }
}

@Component
class Health implements org.springframework.boot.actuate.health.HealthIndicator {
    public Object health() { new org.springframework.web.client.RestTemplate(); return null; }
}

@Component
class Fly {
    @Bean
    public org.springframework.boot.autoconfigure.flyway.FlywayMigrationStrategy strategy() {
        new org.flywaydb.core.Flyway();
        return null;
    }
}

@Component
class Locals extends org.springframework.web.servlet.i18n.AcceptHeaderLocaleResolver {
    public Object resolveLocale(Object request) { return "cy"; }
}
`

func TestRequestClosureLeavesStartupAndActuator(t *testing.T) {
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := model.Types["io/github/resilience4j/ratelimiter/annotation/RateLimiter"]; !ok {
		t.Fatal("the resilience4j @RateLimiter annotation is invisible: a class-level limiter would not enter the closure")
	}
	dir := t.TempDir()
	stubSrc, stubOut := filepath.Join(dir, "stubsrc"), filepath.Join(dir, "stubs")
	appSrc, appOut := filepath.Join(dir, "appsrc"), filepath.Join(dir, "app")
	for _, d := range []string{stubOut, appOut} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var stubFiles []string
	for i, src := range strings.Split(shellStubs, "---") {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		path := filepath.Join(stubSrc, "S"+itoa(i)+".java")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		// One type per file, named by its public type, so javac accepts it.
		name := publicType(src)
		path = filepath.Join(stubSrc, strings.ReplaceAll(pkgOf(src), ".", "/"), name+".java")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stubFiles = append(stubFiles, path)
	}
	cmd := exec.Command(javac, append([]string{"-proc:none", "-g:none", "-d", stubOut}, stubFiles...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stub javac: %v\n%s", err, out)
	}
	appPath := filepath.Join(appSrc, "sample", "App.java")
	if err := os.MkdirAll(filepath.Dir(appPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appPath, []byte(strings.TrimSpace(shellApp)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(javac, "-proc:none", "-g:none", "-classpath", stubOut, "-d", appOut, appPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("app javac: %v\n%s", err, out)
	}
	app, err := appjar.Load(appOut, nil)
	if err != nil {
		t.Fatal(err)
	}
	analysis := New(app, catalog, model)
	hello := analysis.Analyze(spring.Operation{Name: "GET /", Kind: "http", Class: "sample/Api", Method: "hello()Ljava/lang/String;"})
	if !hello.Closes {
		t.Fatalf("GET / should close once actuator health and the Flyway startup bean are out of the request closure; blockers: %+v", hello.Blockers)
	}
	for _, m := range []string{
		"sample/Health.health()Ljava/lang/Object;",
		"sample/Fly.strategy()Lorg/springframework/boot/autoconfigure/flyway/FlywayMigrationStrategy;",
	} {
		if slices.Contains(hello.Methods, m) {
			t.Errorf("GET / closure still contains %s", m)
		}
	}
	if !slices.Contains(hello.Methods, "sample/Locals.resolveLocale(Ljava/lang/Object;)Ljava/lang/Object;") {
		t.Errorf("the locale resolver is not in the HTTP closure: %v", hello.Methods)
	}
	fly := analysis.Analyze(spring.Operation{Name: "uses flyway", Kind: "http", Class: "sample/Api", Method: "usesFlyway()Ljava/lang/String;"})
	if fly.Closes || !blockerNamed(fly, "org/flywaydb/core/Flyway") {
		t.Fatalf("a handler that calls Flyway must still block, closes=%v blockers=%+v", fly.Closes, fly.Blockers)
	}
	client := analysis.Analyze(spring.Operation{Name: "uses client", Kind: "http", Class: "sample/Api", Method: "usesClient()Ljava/lang/String;"})
	if client.Closes || !blockerNamed(client, "org/springframework/web/client/RestTemplate") {
		t.Fatalf("a handler that calls RestTemplate must still block, closes=%v blockers=%+v", client.Closes, client.Blockers)
	}
	reads := analysis.Analyze(spring.Operation{Name: "reads", Kind: "http", Class: "sample/Api", Method: "reads(Lsample/Gate;Lsample/Missing;)Ljava/lang/String;"})
	if !reads.Closes {
		t.Fatalf("reads should close; blockers=%+v", reads.Blockers)
	}
	for _, u := range reads.unreadable {
		if strings.Contains(u, "Gate.value") || strings.Contains(u, "getMessage") {
			t.Errorf("inherited JDK method or annotation element left unresolved: %s", u)
		}
	}
	for _, p := range analysis.Sweep().Participants {
		if p.Class == "sample/Api" && p.Kind == "unclassified" {
			t.Errorf("@RateLimiter made the controller an unclassified participant: %v", p.Via)
		}
	}
}

func blockerNamed(r *Result, name string) bool {
	for _, b := range r.Blockers {
		if b.Name == name || strings.HasPrefix(b.Name, name+".") {
			return true
		}
	}
	return false
}

func publicType(src string) string {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		for _, kind := range []string{"class ", "interface ", "@interface "} {
			if i := strings.Index(line, kind); i >= 0 && strings.Contains(line, "public ") {
				rest := strings.TrimSpace(line[i+len(kind):])
				rest = strings.Fields(rest)[0]
				return rest
			}
		}
	}
	return "Unknown"
}

func pkgOf(src string) string {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			return strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "package ")), ";")
		}
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
