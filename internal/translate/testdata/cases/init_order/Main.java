package cases.init_order;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static final List<String> log = new ArrayList<>();

    static int note(String s, int v) {
        log.add(s);
        return v;
    }

    static class Config {
        static final int CONSTANT = 42;
        static final String NAME = "cfg";
        static int loaded = note("Config.static", 1);
        static final Integer BOXED = note("Config.BOXED", 7);

        static {
            note("Config.block", 0);
        }

        static int value() {
            return loaded * 10;
        }
    }

    static class Base {
        static int baseStatic = note("Base.static", 1);
        int a = note("Base.a", 1);
        int viaVirtual;

        {
            note("Base.init", 0);
        }

        Base() {
            note("Base()", 0);
            viaVirtual = compute();
        }

        int compute() {
            return 1;
        }
    }

    static class Derived extends Base {
        static int derivedStatic = note("Derived.static", 2);
        int b = note("Derived.b", 5);
        final int c;
        String text = "set";
        int[] arr = {1, 2};

        {
            note("Derived.init", 0);
        }

        Derived() {
            super();
            note("Derived()", 0);
            c = b * 2;
        }

        Derived(int x) {
            this();
            note("Derived(int)", 0);
        }

        @Override
        int compute() {
            // Runs from Base(): the fields of Derived are still default.
            note("Derived.compute b=" + b + " text=" + text + " arr=" + (arr == null), 0);
            return b + 100;
        }
    }

    static class Lazy {
        static {
            note("Lazy.static", 0);
        }

        static final int COMPILE_TIME = 5;
        static final int RUN_TIME = note("Lazy.RUN_TIME", 6);

        static void touch() {
        }
    }

    static class A {
        static int x = note("A.x", B.y + 1);
    }

    static class B {
        static int y = note("B.y", A.x + 1);
    }

    static class Holder {
        static final Holder INSTANCE = new Holder();
        static int counter = 10;
        final int snapshot;

        Holder() {
            snapshot = counter;
            counter++;
        }
    }

    interface Defaults {
        int LIMIT = note("Defaults.LIMIT", 9);

        static int limit() {
            return LIMIT;
        }
    }

    enum Level {
        LOW(note("Level.LOW arg", 1)), HIGH(note("Level.HIGH arg", 2));

        static final int COUNT = note("Level.COUNT", values().length);
        final int n;

        Level(int n) {
            this.n = n;
            note("Level(" + n + ")", 0);
        }
    }

    static void dump(String what) {
        System.out.println(what + ": " + log);
        log.clear();
    }

    public static void main(String[] args) {
        System.out.println(Config.CONSTANT + Config.NAME);
        dump("constants do not initialise");
        System.out.println(Config.value() + " " + Config.BOXED);
        dump("first use");
        System.out.println(Config.loaded + Config.value());
        dump("second use");
        Derived d = new Derived();
        dump("new Derived");
        System.out.println(d.a + " " + d.b + " " + d.c + " " + d.viaVirtual + " " + d.text);
        Derived d2 = new Derived(1);
        dump("new Derived(int)");
        System.out.println(d2.viaVirtual + " " + Base.baseStatic + Derived.derivedStatic);
        System.out.println(Lazy.COMPILE_TIME);
        dump("compile-time constant");
        Lazy.touch();
        dump("touch");
        System.out.println(Lazy.RUN_TIME);
        dump("after");
        System.out.println(A.x + " " + B.y);
        dump("cycle");
        System.out.println(Holder.INSTANCE.snapshot + " " + Holder.counter);
        System.out.println(Defaults.limit() + Defaults.LIMIT);
        dump("interface");
        System.out.println(Level.HIGH.n + " " + Level.COUNT + " " + Level.valueOf("LOW"));
        dump("enum");
        Derived[] arr = new Derived[0];
        Derived none = null;
        System.out.println(arr.length + " " + (none instanceof Base));
        dump("no instance");
    }
}
