package main

import (
	"path/filepath"
	"strings"
	"testing"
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
