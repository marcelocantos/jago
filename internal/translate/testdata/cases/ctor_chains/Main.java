package cases.ctor_chains;

public class Main {
    static StringBuilder log = new StringBuilder();

    static int trace(String s, int v) {
        log.append(s).append(' ');
        return v;
    }

    static class A {
        int a1 = trace("A.a1", 1);
        final int a2;

        {
            trace("A.block1", 0);
        }

        A() {
            this(trace("A().arg", 5));
            trace("A()", 0);
        }

        A(int x) {
            trace("A(int)", 0);
            a2 = x;
            init();
        }

        int a3 = trace("A.a3", 3);

        {
            trace("A.block2", 0);
        }

        void init() {
            trace("A.init", 0);
        }
    }

    static class B extends A {
        int b1 = trace("B.b1", 10);
        String name;

        B() {
            super(trace("B().superarg", 7));
            trace("B()", 0);
        }

        B(String name) {
            trace("B(String)", 0);
            this.name = name;
        }

        @Override
        void init() {
            trace("B.init(b1=" + b1 + ",name=" + name + ")", 0);
        }

        {
            trace("B.block", 0);
        }
    }

    static class C extends B {
        static int created = trace("C.static", 0);
        final long stamp;

        C() {
            super("c");
            stamp = a2 + b1;
            trace("C()", 0);
        }
    }

    static class Failing {
        final int value;

        Failing(int v) {
            if (v < 0) {
                throw new IllegalArgumentException("negative " + v);
            }
            value = v;
        }
    }

    static class Holder {
        final Failing f = new Failing(-1);
    }

    static void dump(String what) {
        System.out.println(what + ": " + log.toString().trim());
        log.setLength(0);
    }

    public static void main(String[] args) {
        A a = new A();
        dump("new A()");
        System.out.println(a.a1 + " " + a.a2 + " " + a.a3);
        B b = new B();
        dump("new B()");
        System.out.println(b.a2 + " " + b.b1 + " " + b.name);
        B b2 = new B("n");
        dump("new B(n)");
        System.out.println(b2.a2 + " " + b2.name);
        C c = new C();
        dump("new C()");
        System.out.println(c.stamp + " " + c.name + " " + C.created);
        try {
            new Holder();
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        try {
            new Failing(trace("arg", -5));
        } catch (IllegalArgumentException e) {
            dump("failing");
            System.out.println(e.getMessage());
        }
    }
}
