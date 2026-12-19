package spring

import (
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// Spring's binder takes an indexed list from the first property source
// that has any element: an environment entry for packages[0] replaces
// the packaged list, it does not overwrite only its first element.
func TestReviewIndexedListComesFromOneSource(t *testing.T) {
	app := &appjar.App{Resources: map[string][]byte{
		"application.yml": []byte("spring:\n  temporal:\n    workers-auto-discovery:\n      workflow-packages:\n        - a.one\n        - b.two\n"),
	}, Classes: map[string]*appjar.Entry{}}
	ix := &Index{App: app, Reference: &ReferenceConfig{Environ: []string{"SPRING_TEMPORAL_WORKERSAUTODISCOVERY_WORKFLOWPACKAGES_0_=x.only"}}}
	d, list := ix.PropertyList("spring.temporal.workers-auto-discovery.workflow-packages")
	if d.Decided && len(list) != 1 {
		t.Fatalf("Spring binds [x.only]; PropertyList decided %v", list)
	}
}

// A reference environment can carry system properties through
// JAVA_TOOL_OPTIONS; a property decided while ignoring them is not decided.
func TestReviewJavaToolOptionsSystemProperty(t *testing.T) {
	app := &appjar.App{Resources: map[string][]byte{
		"application.properties": []byte("spring.temporal.namespace=packaged\n"),
	}, Classes: map[string]*appjar.Entry{}}
	ix := &Index{App: app, Reference: &ReferenceConfig{Environ: []string{"JAVA_TOOL_OPTIONS=-Dspring.temporal.namespace=prod"}}}
	d := ix.Property("spring.temporal.namespace")
	if d.Decided && d.Value == "packaged" {
		t.Fatalf("decided %q while JAVA_TOOL_OPTIONS sets the system property to prod", d.Value)
	}
}
