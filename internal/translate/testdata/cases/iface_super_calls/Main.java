package cases.iface_super_calls;

import java.util.function.Supplier;

public class Main {
    interface Greeter {
        default String greet(String who) { return "hello " + who; }
        default int weight() { return 1; }
        String name();
    }

    interface Polite extends Greeter {
        @Override default String greet(String who) { return "dear " + who + "; " + Greeter.super.greet(who); }
        @Override default int weight() { return Greeter.super.weight() + 10; }
    }

    interface Loud extends Greeter {
        @Override default String greet(String who) { return Greeter.super.greet(who).toUpperCase() + "!"; }
    }

    // A third level: its super call reaches the second level's default,
    // which itself makes a super call.
    interface VeryPolite extends Polite {
        @Override default String greet(String who) { return "most " + Polite.super.greet(who); }
        @Override default int weight() { return Polite.super.weight() * 2; }
        // The super call inside a lambda in a default method.
        default String lazy(String who) {
            Supplier<String> s = () -> Polite.super.greet(who) + "?";
            return s.get();
        }
    }

    static class Plain implements Greeter {
        public String name() { return "plain"; }
    }

    static class Both implements Polite, Loud {
        public String name() { return "both"; }
        @Override public String greet(String who) {
            return "[" + Polite.super.greet(who) + "|" + Loud.super.greet(who) + "]";
        }
        @Override public int weight() { return Polite.super.weight() + 100; }
    }

    static class Very implements VeryPolite {
        public String name() { return "very"; }
    }

    // A class whose super call is in a lambda.
    static class Deferred implements Polite {
        public String name() { return "deferred"; }
        Supplier<String> later(String who) { return () -> Polite.super.greet(who) + "..."; }
    }

    public static void main(String[] args) {
        Greeter[] gs = { new Plain(), new Both(), new Very(), new Deferred() };
        for (Greeter g : gs) {
            System.out.println(g.name() + ": " + g.greet("ann") + " / " + g.weight());
        }
        System.out.println(new Very().lazy("bob"));
        System.out.println(new Deferred().later("cy").get());
        Polite p = new Both();
        Loud l = new Both();
        System.out.println(p.greet("x") + " " + l.greet("y"));
    }
}
