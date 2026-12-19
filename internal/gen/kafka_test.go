// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import "testing"

func TestJavaMethodName(t *testing.T) {
	for key, want := range map[string]string{
		"a/b/C.on(Ljava/lang/String;)V":              "a.b.C#on(java.lang.String)",
		"a/b/C$D.on()V":                              "a.b.C$D#on()",
		"C.m(I[Ljava/lang/String;[[JZ)V":             "C#m(int,[Ljava.lang.String;,[[J,boolean)",
		"p/C.m(Ljava/util/List;D)Ljava/lang/Object;": "p.C#m(java.util.List,double)",
	} {
		if got := JavaMethodName(key); got != want {
			t.Errorf("JavaMethodName(%q) = %q, want %q", key, got, want)
		}
	}
}
