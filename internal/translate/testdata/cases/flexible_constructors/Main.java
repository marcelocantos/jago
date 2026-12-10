package cases.flexible_constructors;

import java.util.ArrayList;
import java.util.List;

// Flexible constructor bodies (JEP 513, Java 25): statements before
// super(...) or this(...). Validation that throws, locals, arguments
// computed first, fields assigned before the superclass constructor
// runs, and the order of initialisation the JVM then uses: the field
// initialisers of the class still run after super(...) returns.
public class Main {
    static final List<String> log = new ArrayList<>();

    static class Base {
        final String name;

        Base(String name) {
            log.add("Base(" + name + ")");
            this.name = name;
            describe();
        }

        void describe() {
            log.add("Base.describe");
        }
    }

    static class Derived extends Base {
        private final int value;       // assigned before super(...)
        private String label = "init"; // initialiser: runs after super(...)
        private int counter;           // no initialiser, no assignment: zero

        {
            log.add("Derived initialiser block, label=" + label);
        }

        Derived(int v) {
            if (v < 0) {
                throw new IllegalArgumentException("negative: " + v);
            }
            int doubled = v * 2;
            this.value = doubled;
            log.add("prologue: doubled=" + doubled);
            super("derived-" + doubled);
            log.add("body: value=" + value + " label=" + label);
        }

        Derived(String s) {
            var parsed = Integer.parseInt(s.trim());
            this(parsed);
            log.add("Derived(String) body");
        }

        Derived() {
            this(computeDefault());
            log.add("Derived() body");
        }

        static int computeDefault() {
            log.add("computeDefault");
            return 7;
        }

        @Override
        void describe() {
            // called from Base's constructor: value was assigned before
            // super(...), label has not been initialised yet
            log.add("Derived.describe value=" + value + " label=" + label + " counter=" + counter);
        }
    }

    static class Checked extends Base {
        Checked(String raw) {
            String cleaned;
            try {
                cleaned = raw.strip().toUpperCase();
            } catch (NullPointerException e) {
                cleaned = "NULL";
            }
            for (int i = 0; i < 2; i++) {
                cleaned = cleaned + i;
            }
            switch (cleaned.length()) {
                case 3 -> cleaned = cleaned + "!";
                default -> cleaned = cleaned + "?";
            }
            super(cleaned);
        }
    }

    static class Outer {
        final String tag;

        Outer(String tag) {
            this.tag = tag;
        }

        class Inner extends Base {
            final int n;

            Inner(int n) {
                this.n = n * 3;
                super(tag + n);
                log.add("Inner body n=" + this.n + " tag=" + tag);
            }

            @Override
            void describe() {
                log.add("Inner.describe n=" + n);
            }
        }
    }

    static class Generic<T extends Comparable<T>> extends Base {
        final T max;

        Generic(T a, T b) {
            T chosen = a.compareTo(b) >= 0 ? a : b;
            this.max = chosen;
            super("max=" + chosen);
        }
    }

    static void flush(String title) {
        System.out.println(title + ": " + log);
        log.clear();
    }

    public static void main(String[] args) {
        new Derived(5);
        flush("Derived(int)");
        new Derived(" 21 ");
        flush("Derived(String)");
        new Derived();
        flush("Derived()");
        try {
            new Derived(-1);
        } catch (IllegalArgumentException e) {
            System.out.println("rejected: " + e.getMessage());
        }
        flush("after rejection");
        try {
            new Derived("x1");
        } catch (NumberFormatException e) {
            System.out.println("rejected: " + e.getMessage());
        }
        flush("after bad string");
        System.out.println(new Checked(" abc ").name + " " + new Checked(null).name);
        flush("Checked");
        Outer.Inner in = new Outer("t").new Inner(4);
        System.out.println(in.name + " " + in.n);
        flush("Inner");
        System.out.println(new Generic<>(3, 9).max + " " + new Generic<>("b", "a").max);
        flush("Generic");
    }
}
