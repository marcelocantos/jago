package spring

import (
	"os"
	"path/filepath"
	"testing"
)

// Review 2: TestOnePropertyReader is lexical. These seeded reads each
// decide a Spring property from packaged configuration without
// importing rt/config or a YAML parser, calling IsBootConfiguration or
// writing a string literal that ends in .properties/.yml/.yaml. The
// rule must name every one of them; today it names none.
func TestReview2OnePropertyReaderCatchesComputedAndHelperReads(t *testing.T) {
	for name, body := range map[string]string{
		"concatenated filename": `package spring

func (c *registrationChannels) entryProperty(family string) string {
	data := c.ix.App.Resources["application."+"yml"]
	if len(data) != 0 {
		return string(data)
	}
	return ""
}
`,
		"formatted filename": `package spring

import "fmt"

func (c *registrationChannels) entryProperty(family string) string {
	return string(c.ix.App.Resources[fmt.Sprintf("application.%s", "yml")])
}
`,
		"scan every resource for the key": `package spring

import "strings"

func (c *registrationChannels) entryProperty(family string) string {
	for _, data := range c.ix.App.Resources {
		if strings.Contains(string(data), "spring.temporal.workers") {
			return "set"
		}
	}
	return ""
}
`,
		"helper on the archive": `package spring

func (c *registrationChannels) entryProperty(family string) string {
	return c.ix.App.PackagedValue("spring.temporal.workers")
}
`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "provider_entries.go"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := directPropertyReads(t, dir); len(got) == 0 {
				t.Fatalf("a read of packaged configuration that names no file the rule knows passed unreported:\n%s", body)
			}
		})
	}
}
