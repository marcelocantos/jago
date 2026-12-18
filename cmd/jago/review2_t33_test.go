package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// Boot dispatches an error to server.error.path (default /error)
// whatever a controller's own mapping says. A controller mapped
// ${server.error.path:/other} follows the property when it is set, but
// with it unset it maps /other while the dispatch goes to /error, so no
// handler answers. This passes today, but only because the mapping's
// path is "/${server.error.path:/other}" (a leading slash is added), so
// the HasPrefix(op.Path, "${server.error.path") branch of
// errorControllerGap never matches: that branch is dead code, and Boot's
// own ${server.error.path:${error.path:/error}} mapping is over-refused.
// A guard that the placeholder default is never read as the error path.
func TestReview2ErrorControllerPlaceholderDefaultIsNotTheErrorPath(t *testing.T) {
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
  @RequestMapping("${server.error.path:/other}") public String error() { return "oops"; }
}`,
	}, nil, extra)
	rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Dir: t.TempDir()}})
	t.Logf("status=%s\n%s", rep.Status, renderTry(rep))
	if rep.Status == "complete" {
		t.Fatalf("nothing sets server.error.path, so errors go to /error, which the controller (mapped to its default /other) does not answer, yet the report is complete:\n%s", renderTry(rep))
	}
}
