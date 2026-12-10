//go:build jagoreview

package audit_test

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

func TestConfigProbe(t *testing.T) {
	if os.Getenv("R3_MODE") == "" {
		t.Skip("run through config_trials.py")
	}
	versions, err := jdbctest.LibraryVersions()
	if err != nil {
		t.Fatal(err)
	}
	if err := jdbc.UseLibraryVersions(versions); err != nil {
		t.Fatal(err)
	}
	env, err := config.Load(&config.Args{Dir: t.TempDir(), Args: os.Args[argumentStart():], Environ: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := jdbc.NewDataSource(env)
	if err != nil {
		t.Fatal(err)
	}
	defer ds.Close()
	jt, err := jdbc.NewTemplateFromEnv(ds, env)
	if err != nil {
		t.Fatal(err)
	}
	th := java.NewThread(context.Background(), "review")
	jt.Execute(th, "SET review.token = 'old'")
	if os.Getenv("R3_MODE") == "pool-name" {
		held := ds.GetConnection(th)
		defer held.CloseOn(th)
		defer func() {
			thrown := java.Caught(recover())
			if thrown == nil || thrown.Class_().GetName() != "org.springframework.jdbc.CannotGetJdbcConnectionException" {
				t.Fatal("expected exhausted pool")
			}
			name, _, _ := strings.Cut(thrown.GetCause().GetMessage(), " - ")
			fmt.Println("@@result", name)
		}()
		jt.QueryForObjectType(th, "SELECT 41", java.JDKClass("java.lang.Integer"))
		return
	}
	delay, err := strconv.Atoi(os.Getenv("R3_WAIT"))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Duration(delay) * time.Millisecond)
	sql := "SELECT (40 + 2)::text"
	switch os.Getenv("R3_MODE") {
	case "count":
		sql = "SELECT count(*)::text FROM pg_stat_activity WHERE application_name = current_setting('application_name')"
	case "token":
		sql = "SELECT coalesce(current_setting('review.token', true), 'new')"
	case "name":
		sql = "SELECT current_setting('application_name')"
	}
	fmt.Println("@@result", jt.QueryForObjectType(th, sql, java.JDKClass("java.lang.String")))
}

func argumentStart() int {
	for i, s := range os.Args {
		if s == "--" {
			return i + 1
		}
	}
	return len(os.Args)
}

func TestJpaOpenInViewBoundary(t *testing.T) {
	for _, value := range []string{"absent", "true", "invalid", "false"} {
		env := jdbctest.Env{}
		if value != "absent" {
			env["spring.jpa.open-in-view"] = value
		}
		_, err := jdbc.NewJpaTransactionManager(nil, env.Load())
		if value == "false" {
			if err != nil {
				t.Errorf("open-in-view=false: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "spring.jpa.open-in-view") {
			t.Errorf("open-in-view=%s: expected a refusal naming the property, got %v", value, err)
		}
	}
}
