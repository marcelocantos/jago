// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import "testing"

// A call's receiver is known to be what an earlier call returned, with
// that call's known arguments, through a local variable and a cast, until
// a join; what Args and Values report is unchanged by it.
func TestReceiverIsAKnownCallResult(t *testing.T) {
	c := compileOne(t, "R", `class R {
	interface I { String run(String s); }
	static Object make(Class<?> c, String tag) { return null; }
	static I field;
	static void sink(Object o) {}
	static String direct() { I i = (I) make(I.class, "t"); return i.run("x"); }
	static String chained() { return ((I) make(I.class, "t")).run("x"); }
	static String fromField() { return field.run("x"); }
	static String param(I i) { return i.run("x"); }
	static String branched(boolean f) { I i = (I) make(I.class, "t"); if (f) i = field; return i.run("x"); }
	static void argument() { sink(make(I.class, "t")); }
}`)
	recv := func(method string) *CallResult { return refTo(t, c, method, "run").RecvCall }
	for _, m := range []string{"direct", "chained"} {
		got := recv(m)
		if got == nil || got.Member.Name != "make" || len(got.Args) != 2 {
			t.Fatalf("%s: RecvCall = %+v, want the call to make", m, got)
		}
		if k, _ := got.Args[0].(ClassConst); k.Name != "R$I" || got.Args[1] != "t" {
			t.Errorf("%s: RecvCall args = %v", m, got.Args)
		}
	}
	for _, m := range []string{"fromField", "param", "branched"} {
		if got := recv(m); got != nil {
			t.Errorf("%s: RecvCall = %+v, want unknown", m, got)
		}
	}
	// A call result is not a constant: Args and Values stay unknown.
	ref := refTo(t, c, "argument", "sink")
	if ref.Args[0] != nil || ref.Values[0] != nil {
		t.Errorf("a call result leaked into Args/Values: %v %v", ref.Args, ref.Values)
	}
}
