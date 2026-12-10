//go:build jagoreview

// Command bindprobe checks the round-2 property sample through rt/config:
// a command-line argument, an environment variable, and a YAML document.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/web"
)

func main() {
	propsPath := "docs/reviews/rt-web-round2/results/properties.json"
	outPath := "docs/reviews/rt-web-round2/results/bind.json"
	if len(os.Args) > 1 {
		propsPath = os.Args[1]
	}
	if len(os.Args) > 2 {
		outPath = os.Args[2]
	}
	raw, err := os.ReadFile(propsPath)
	if err != nil {
		fatal(err)
	}
	var props map[string]struct {
		Refused15 []string `json:"refused15"`
	}
	if err := json.Unmarshal(raw, &props); err != nil {
		fatal(err)
	}
	var rows []map[string]string
	for line, rep := range props {
		for _, name := range rep.Refused15 {
			for _, form := range []string{"args", "env", "yaml"} {
				err := bind(line, name, form)
				row := map[string]string{"line": line, "name": name, "form": form}
				if err == nil {
					row["kind"] = "accepted"
					row["note"] = "refused property was accepted"
				} else if strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "not implemented") {
					row["kind"] = "refused"
					row["note"] = err.Error()
				} else {
					row["kind"] = "other"
					row["note"] = err.Error()
				}
				rows = append(rows, row)
				fmt.Printf("%s %s %s %s\n", line, form, row["kind"], name)
			}
		}
	}
	enc, _ := json.MarshalIndent(rows, "", "  ")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fatal(err)
	}
	if err := os.WriteFile(outPath, append(enc, '\n'), 0o644); err != nil {
		fatal(err)
	}
}

func bind(line, name, form string) error {
	dir, err := os.MkdirTemp("", "jago-review-bind-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	args := &config.Args{Dir: dir}
	value := "jago-review-value"
	switch form {
	case "args":
		args.Args = []string{"--" + name + "=" + value}
	case "env":
		args.Environ = []string{envName(name) + "=" + value}
	case "yaml":
		if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(yamlDoc(name, value)), 0o644); err != nil {
			return err
		}
	}
	env, err := config.Load(args)
	if err != nil {
		return err
	}
	_, err = web.ConfigFromSource(line, &web.PropertySource{Get: env.Get, Keys: env.Keys})
	return err
}

func envName(name string) string {
	return strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(name))
}

func yamlDoc(name, value string) string {
	parts := strings.Split(name, ".")
	var b strings.Builder
	for i, p := range parts {
		for n := 0; n < i; n++ {
			b.WriteString("  ")
		}
		if i == len(parts)-1 {
			fmt.Fprintf(&b, "%s: %q\n", p, value)
		} else {
			fmt.Fprintf(&b, "%s:\n", p)
		}
	}
	return b.String()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "bindprobe:", err)
	os.Exit(2)
}
