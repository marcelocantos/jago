package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// The error dispatch goes to server.error.path. A controller that maps
// /error while the application moves the error path to /oops maps no
// handler at the error path, the class errorControllerGap names.
func TestReviewErrorControllerFollowsErrorPath(t *testing.T) {
	fixture := newSpringFixture(t)
	extra := filterJars(fixture)
	for _, file := range filepath.SplitList(fixture.cp) {
		if name := filepath.Base(file); strings.HasPrefix(name, "spring-boot-webmvc-") {
			extra["BOOT-INF/lib/"+name] = file
		}
	}
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": requestsWitness("/x/ok", "/x/boom"),
		"example/Api.java": filterAPI,
		"example/Oops.java": `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.web.bind.annotation.*;
@RestController public class Oops implements ErrorController {
  @RequestMapping("/error") public String error() { return "oops"; }
}`,
	}, map[string][]byte{"BOOT-INF/classes/application.properties": []byte("server.error.path=/oops\n")}, extra)
	rep, _ := assess(tryOptions{Path: jar})
	if rep.Status == "complete" {
		t.Fatalf("error path moved to /oops, controller maps /error, yet the report is complete:\n%s", renderTry(rep))
	}
}

// The error path is a Spring property: a controller at the moved path
// is decided, and the environment can move it back.
func TestTryErrorControllerAtMovedErrorPath(t *testing.T) {
	fixture := newSpringFixture(t)
	extra := filterJars(fixture)
	for _, file := range filepath.SplitList(fixture.cp) {
		if name := filepath.Base(file); strings.HasPrefix(name, "spring-boot-webmvc-") {
			extra["BOOT-INF/lib/"+name] = file
		}
	}
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": requestsWitness("/x/ok", "/x/boom"),
		"example/Api.java": filterAPI,
		"example/Oops.java": `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.web.bind.annotation.*;
@RestController public class Oops implements ErrorController {
  @RequestMapping("/oops") public String error() { return "oops"; }
}`,
	}, map[string][]byte{"BOOT-INF/classes/application.properties": []byte("server.error.path=/oops\n")}, extra)
	rep, _ := assess(tryOptions{Path: jar})
	if text := renderTry(rep); rep.Status != "complete" || strings.Contains(text, "ErrorController and maps no") {
		t.Fatalf("the controller maps the error path /oops, yet it is not decided:\n%s", text)
	}
	rep, _ = assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Environ: []string{"SERVER_ERROR_PATH=/error"}}})
	if text := renderTry(rep); rep.Status == "complete" || !strings.Contains(text, "maps no /error handler") {
		t.Fatalf("the environment moves the error path to /error, which the controller does not map:\n%s", text)
	}
}

// Boot's own mapping, ${server.error.path:${error.path:/error}}, is
// resolved as Spring resolves it: it answers the error dispatch unless
// error.path moves it away from server.error.path's default.
func TestTryErrorControllerWithBootsOwnMapping(t *testing.T) {
	fixture := newSpringFixture(t)
	extra := filterJars(fixture)
	for _, file := range filepath.SplitList(fixture.cp) {
		if name := filepath.Base(file); strings.HasPrefix(name, "spring-boot-webmvc-") {
			extra["BOOT-INF/lib/"+name] = file
		}
	}
	sources := func() map[string]string {
		return map[string]string{
			"example/App.java": requestsWitness("/x/ok", "/x/boom"),
			"example/Api.java": filterAPI,
			"example/Oops.java": `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.web.bind.annotation.*;
@RestController public class Oops implements ErrorController {
  @RequestMapping("${server.error.path:${error.path:/error}}") public String error() { return "oops"; }
}`,
		}
	}
	for _, tc := range []struct {
		name     string
		props    string
		complete bool
	}{
		{"nothing set", "", true},
		{"server.error.path moves both", "server.error.path=/oops\n", true},
		{"error.path moves only the mapping", "error.path=/legacy\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var res map[string][]byte
			if tc.props != "" {
				res = map[string][]byte{"BOOT-INF/classes/application.properties": []byte(tc.props)}
			}
			jar := fixture.jar(t, "example.App", sources(), res, extra)
			rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Dir: t.TempDir()}})
			text := renderTry(rep)
			decided := rep.Status == "complete" && !strings.Contains(text, "ErrorController and maps no") &&
				!strings.Contains(text, "whether it maps the error path")
			if decided != tc.complete {
				t.Fatalf("error dispatch decided=%v, want %v:\n%s", decided, tc.complete, text)
			}
		})
	}
}
