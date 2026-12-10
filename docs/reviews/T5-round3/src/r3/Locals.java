package r3;

/** Local and anonymous classes in every position the review asked for. */
public class Locals {
    int field = 1;

    public Locals() {
        this(1);
        final int after = 3;
        class AfterThis {
            AfterThis() {
                tick("after0");
            }

            AfterThis(int n) {
                tick("afterN");
                use(n + after + field);
            }
        }
        new AfterThis();
        new AfterThis(after);
    }

    public Locals(int p) {
        final int local = p + 1;
        class InCtor {
            InCtor() {
                tick("ctor0");
            }

            InCtor(int n) {
                tick("ctorN");
                use(n + p + local + field);
            }

            InCtor(String s) {
                tick("ctorS");
                use(s.length() + p);
            }
        }
        new InCtor();
        new InCtor(p);
        new InCtor("a");
        new Base(p) {
            int x = tick("anonCtorField");

            {
                tick("anonCtorInit");
            }

            void m() {
                tick("anonCtorMethod");
                use(p + field + x);
            }
        }.m();
        new Base() {
            void m() {
                tick("anonCtorNone");
            }
        }.m();
    }

    static {
        final int s = 2;
        class InClinit {
            InClinit() {
                tick("clinit0");
            }

            InClinit(int n) {
                tick("clinitN");
                use(n + s);
            }
        }
        new InClinit();
        new InClinit(s);
        new Base(s) {
            void m() {
                tick("anonClinit");
                use(s);
            }
        }.m();
    }

    {
        final int b = 2;
        class InBlock {
            InBlock() {
                tick("blk0");
                use(b + field);
            }

            InBlock(int n) {
                tick("blkN");
                use(n + b);
            }
        }
        new InBlock();
        new InBlock(b);
    }

    void inLambda(int p) {
        final int local = p * 2;
        Runnable r = () -> {
            class InLambda {
                InLambda() {
                    tick("lam0");
                }

                InLambda(int n) {
                    tick("lamN");
                    use(n + p + local + field);
                }
            }
            new InLambda();
            new InLambda(local);
            new Base() {
                void m() {
                    tick("anonLambda");
                    use(p + field);
                }
            }.m();
        };
        r.run();
    }

    void nestedLocals(int p) {
        final String s = "s" + p;
        class Outer {
            Outer() {
                tick("outer0");
            }

            Outer(int n) {
                tick("outerN");
                use(n);
            }

            void nest() {
                final int inner = p;
                class Inner {
                    Inner() {
                        tick("inner0");
                        use(inner);
                    }

                    Inner(String t) {
                        tick("innerS");
                        use(t.length() + s.length() + field);
                    }
                }
                new Inner();
                new Inner(s);
            }
        }
        new Outer().nest();
        new Outer(p).nest();
    }

    static void captureNone() {
        class None {
            None() {
                tick("none0");
            }

            None(int n) {
                tick("noneN");
                use(n);
            }

            None(int a, int b) {
                tick("noneAB");
                use(a + b);
            }
        }
        new None();
        new None(1);
        new None(1, 2);
    }

    void captureLocalOnly() {
        final int only = 7;
        class Cap {
            Cap() {
                tick("cap0");
                use(only);
            }

            Cap(int n) {
                tick("capN");
                use(only + n);
            }
        }
        new Cap();
        new Cap(1);
    }

    void capOuterThis() {
        class C {
            C() {
                tick("outerThis0");
                use(field);
            }

            C(int n) {
                tick("outerThisN");
                use(field + n);
            }
        }
        new C();
        new C(3);
    }

    void capBoth(int p) {
        class C {
            C() {
                tick("both0");
                use(field + p);
            }

            C(String s) {
                tick("bothS");
                use(s.length() + field + p);
            }
        }
        new C();
        new C("z");
    }

    void explicitThis() {
        Locals self = this;
        class C {
            C() {
                tick("self0");
                use(self.field);
            }

            C(int n) {
                tick("selfN");
                use(self.field + n);
            }
        }
        new C();
        new C(1);
    }

    void defaultLocal(int p) {
        final int x = p;
        class D {
            int v() {
                return x + field;
            }
        }
        use(new D().v());
    }

    void varargs(int p) {
        final String s = "s";
        class V {
            V(int... ns) {
                tick("v0");
                use(ns.length + p + s.length());
            }

            V(String a, int... ns) {
                tick("v1");
                use(a.length() + ns.length + p);
            }
        }
        new V(1, 2);
        new V("a", 1);
    }

    void genericCtor(int p) {
        class G {
            <T> G(T t) {
                tick("gT");
                use(t.hashCode() + p);
            }

            G(int n) {
                tick("gI");
                use(n + p);
            }
        }
        new G("t");
        new G(p);
    }

    static int tick(String s) {
        return s.length();
    }

    static int use(int n) {
        return n;
    }
}
