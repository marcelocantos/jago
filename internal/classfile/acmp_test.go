// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import "testing"

// if_acmpeq and if_acmpne record the two operand types and any
// interned constant or null, so a closure can tell a String == whose
// JVM answer is fixed from one Go cannot reproduce (🎯T47).
func TestIfAcmpRecordsStringOperands(t *testing.T) {
	c := compileOne(t, "A", `class A {
	static boolean vars(String a, String b) { return a == b; }
	static boolean lit(String a) { return a == "x"; }
	static boolean stored() { String q = "a"; return q == "a"; }
	static boolean nul(String a) { return null == a; }
	static boolean ints(Object a, Object b) { return a == b; }
}`)
	find := func(method string) Ref {
		t.Helper()
		for _, m := range c.Methods {
			if m.Name != method || m.Code == nil {
				continue
			}
			for _, r := range m.Code.Refs {
				if r.Op == OpIfacmpeq || r.Op == OpIfacmpne {
					return r
				}
			}
		}
		t.Fatalf("no if_acmp in %s", method)
		return Ref{}
	}
	vars := find("vars")
	if len(vars.ArgTypes) != 2 || vars.ArgTypes[0] != "java/lang/String" || vars.ArgTypes[1] != "java/lang/String" {
		t.Errorf("vars ArgTypes = %q", vars.ArgTypes)
	}
	lit := find("lit")
	if len(lit.Args) != 2 {
		t.Fatalf("lit Args = %v", lit.Args)
	}
	if _, ok := lit.Args[1].(string); !ok {
		t.Errorf("lit right operand = %#v, want the interned constant", lit.Args[1])
	}
	if len(lit.ArgLocal) != 2 || lit.ArgLocal[1] {
		t.Errorf("lit right operand ArgLocal = %v, want the ldc on the stack", lit.ArgLocal)
	}
	stored := find("stored")
	if len(stored.ArgLocal) != 2 || !stored.ArgLocal[0] {
		t.Errorf("stored left operand ArgLocal = %v, want the local load", stored.ArgLocal)
	}
	nul := find("nul")
	if _, ok := nul.Args[0].(Null); !ok {
		t.Errorf("nul left operand = %#v, want Null", nul.Args[0])
	}
	ints := find("ints")
	if len(ints.ArgTypes) != 2 || ints.ArgTypes[0] != "" || ints.ArgTypes[1] != "" {
		t.Errorf("Object operands ArgTypes = %q, want unknown (Object bounds nothing)", ints.ArgTypes)
	}
}
