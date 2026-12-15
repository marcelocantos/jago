// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestAnonymousRequestsBeforeRepository(t *testing.T) {
	s, err := newServer(nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange := func(path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		got := httptest.NewRecorder()
		s.ServeHTTP(got, httptest.NewRequest(http.MethodGet, path, nil))
		if got.Code != status {
			t.Fatalf("GET %s returned %d, want %d: %s", path, got.Code, status, got.Body.String())
		}
		return got
	}
	exchange("/courts/search", http.StatusBadRequest)
	exchange("/courts/search?prefix=BB", http.StatusInternalServerError)
	first := exchange("/courts/all", http.StatusUnauthorized)
	second := exchange("/courts/all", http.StatusUnauthorized)
	cookie := first.Header().Get("Set-Cookie")
	wantCookie := regexp.MustCompile(`^JSESSIONID=[0-9A-F]{32}; Path=/; HttpOnly$`)
	if first.Header().Get("WWW-Authenticate") != "Bearer" || first.Body.Len() != 0 ||
		!wantCookie.MatchString(cookie) || cookie == second.Header().Get("Set-Cookie") {
		t.Fatalf("anonymous denial did not issue a fresh session cookie and a bare bearer challenge: %v", first.Header())
	}
}
