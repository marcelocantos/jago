package cases.adv_anonymous_capture;

import java.util.function.Supplier;

// Anonymous and local classes: captured locals are copies taken at
// creation; an anonymous class's initialiser runs after the superclass
// constructor, which can call an overridden method that sees default
// field values; this-escapes.
public class Main {
    static abstract class Base {
        String seen;
        Base() { seen = describe(); }
        abstract String describe();
    }

    public static void main(String[] args) {
        int k = 7;
        String[] holder = {"a"};
        Supplier<String> s = new Supplier<>() {
            final String mine = "field" + k;
            int count;
            public String get() { count++; return mine + holder[0] + count; }
        };
        holder[0] = "b";
        System.out.println(s.get() + " " + s.get());
        Base b = new Base() {
            final String name = "anon";
            String late = "late";
            String describe() { return name + "/" + late; }
        };
        System.out.println(b.seen + " " + b.describe());
        class Counter {
            int n;
            Runnable inc() { return () -> n += k; }
        }
        Counter c = new Counter();
        Runnable r = c.inc();
        r.run(); r.run();
        System.out.println(c.n);
        Object o = new Object() { public String toString() { return "custom " + k; } };
        System.out.println(o + " " + o.getClass().getSuperclass().getSimpleName());
    }
}
