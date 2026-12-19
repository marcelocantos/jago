// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// @ConditionalOnJndi folds to false only when no provider can exist:
// no jndi.properties and, with a reference configuration, no
// java.naming.factory.initial in it. Without a reference the build
// universe keeps G27. Every answer says why.
func TestJndiProviderIsDecidedThroughTheReader(t *testing.T) {
	app := func(res map[string][]byte) *appjar.App {
		return &appjar.App{Resources: res, Classes: map[string]*appjar.Entry{}, LibResources: map[string]bool{}}
	}
	for _, tc := range []struct {
		name   string
		res    map[string][]byte
		ref    *ReferenceConfig
		absent bool
		why    string
	}{
		{name: "build universe (G27)", absent: true, why: "G27"},
		{name: "reference without the property", ref: &ReferenceConfig{}, absent: true, why: "reference configuration sets no java.naming.factory.initial"},
		{name: "system property", ref: &ReferenceConfig{SystemProperties: []string{"java.naming.factory.initial=com.example.Factory"}}, why: "reference configuration sets java.naming.factory.initial"},
		{name: "JAVA_TOOL_OPTIONS", ref: &ReferenceConfig{Environ: []string{"JAVA_TOOL_OPTIONS=-Djava.naming.factory.initial=com.example.Factory"}}, why: "reference configuration sets java.naming.factory.initial"},
		{name: "reference that does not load", ref: &ReferenceConfig{Environ: []string{`JAVA_TOOL_OPTIONS=-Dx="y"`}}, why: "is not decided"},
		{name: "jndi.properties", res: map[string][]byte{"jndi.properties": []byte("java.naming.factory.initial=x\n")}, ref: &ReferenceConfig{}, why: "jndi.properties on the class path"},
		{name: "jndi.properties, no reference", res: map[string][]byte{"jndi.properties": nil}, why: "jndi.properties on the class path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tc.res
			if res == nil {
				res = map[string][]byte{}
			}
			ix := &Index{App: app(res), Reference: tc.ref}
			absent, why := ix.jndiProvider()
			if absent != tc.absent || !strings.Contains(why, tc.why) {
				t.Fatalf("absent=%v why=%q; want %v naming %q", absent, why, tc.absent, tc.why)
			}
			if strings.Contains(why, "not part of the configuration") {
				t.Fatalf("reason says system properties are not configuration: %q", why)
			}
		})
	}
}
