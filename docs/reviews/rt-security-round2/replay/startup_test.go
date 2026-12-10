//go:build jagoreview

package review_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/security"
)

func TestConfigurationProperties(t *testing.T) {
	rows, err := os.ReadFile(os.Getenv("REVIEW_PROPERTIES"))
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"6.5.11", "7.0.2", "7.1.2", "7.2.0"} {
		t.Run(version, func(t *testing.T) {
			if err := security.UseVersion(version); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			for _, row := range strings.Split(strings.TrimSpace(string(rows)), "\n") {
				key, value, ok := strings.Cut(row, "\t")
				if !ok {
					t.Fatal("invalid input row", row)
				}
				if err := os.WriteFile(filepath.Join(dir, "application.properties"), []byte(key+"="+value+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
				env, err := config.Load(&config.Args{Dir: dir, Environ: []string{}})
				if err != nil {
					t.Fatal(err)
				}
				_, err = security.NewConfiguration(security.ConfigurationFromBeans(env, nil, nil, nil, nil))
				var refusal *security.NotImplementedError
				if !errors.As(err, &refusal) || !strings.Contains(refusal.Member, key) {
					t.Errorf("%s: expected a refusal naming the key, got %v", key, err)
					continue
				}
				t.Logf("%s\t%s", key, refusal.Member)
			}
		})
	}
}
