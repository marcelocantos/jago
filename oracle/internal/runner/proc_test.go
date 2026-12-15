// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

func TestIdentityUsesServiceEnvironmentAndDirectory(t *testing.T) {
	dir := t.TempDir()
	id := strings.Repeat("1", 64)
	t.Setenv("JAGO_TEST_BUILD", strings.Repeat("2", 64))
	command := []string{"/bin/sh", "-c", "test -f build && printf '%s\\n' \"$JAGO_TEST_BUILD\""}
	st := &suite.Stand{FileDir: dir, Dir: "${work}", Command: command, Identity: command,
		Env: map[string]string{"JAGO_TEST_BUILD": "${id}"}}
	work := filepath.Join(dir, "service")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "build"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"id": id, "work": "service"}
	log := filepath.Join(dir, "service.log")
	service, err := startProc(st, vars, log)
	if err != nil {
		t.Fatal(err)
	}
	<-service.done
	contents, err := os.ReadFile(log)
	if err != nil || !strings.HasSuffix(string(contents), "\n"+id+"\n") {
		t.Fatalf("service did not use stand environment and working directory: %s, %v", contents, err)
	}
	got, err := readIdentity(context.Background(), st, vars)
	if err != nil || got != id {
		t.Fatalf("identified %q, service used %q: %v", got, id, err)
	}
}

func TestRequestObservationMustMatchExpectation(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer service.Close()
	proxy, err := pgwire.Listen("127.0.0.1:0", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	for _, expectAbsent := range []bool{false, true} {
		r := &caseRun{e: &env{args: &Args{CheckExpect: true}}, rec: &model.Case{}, hung: &atomic.Bool{},
			proxy: proxy, drv: newDriver(service.URL, suite.Defaults{}, time.Second)}
		req := &suite.Request{Name: "rollback", Method: "POST", Path: "/", During: []*suite.Peer{
			{Name: "commit", At: suite.AtBeforeCommit, SQL: "SELECT 1", ExpectAbsent: expectAbsent},
		}}
		err := r.request(context.Background(), req, 0, "", nil)
		r.drv.close()
		if expectAbsent && err != nil || !expectAbsent && (err == nil || !strings.Contains(err.Error(), "never came")) {
			t.Errorf("expectAbsent=%t: %v", expectAbsent, err)
		}
		if len(r.peers) != 1 || r.peers[0].Fired {
			t.Errorf("the recording must retain the absent observation: %+v", r.peers)
		}
	}
}
