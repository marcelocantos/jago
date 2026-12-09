package cases.thread_token;

import fakepack.Ledger;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Supplier;

public class Main {
    interface Step {
        String run(String in);
    }

    interface Pure {
        int size(String s);
    }

    static final Ledger LEDGER = new Ledger("L");

    static class Recording implements Step {
        public String run(String in) {
            LEDGER.record("step " + in);
            return in + "!";
        }
    }

    static class Quiet implements Step {
        public String run(String in) {
            return in + ".";
        }
    }

    static abstract class Service {
        abstract void handle(String what);

        void twice(String what) {
            handle(what);
            handle(what);
        }

        int pure(int x) {
            return x * 2;
        }
    }

    static class Audited extends Service {
        void handle(String what) {
            LEDGER.record("audited " + what);
        }
    }

    static class Silent extends Service {
        int handled = 0;

        void handle(String what) {
            handled++;
        }
    }

    final Ledger own;

    Main(String name) {
        own = new Ledger(name);
        own.record("constructed");
    }

    void viaLambda() {
        Runnable r = () -> own.record("lambda");
        r.run();
        Supplier<Integer> count = () -> Ledger.entries().size();
        System.out.println("count " + count.get());
    }

    Runnable viaAnonymous(String tag) {
        return new Runnable() {
            public void run() {
                own.record("anonymous " + tag);
            }
        };
    }

    static int untouched(int a, int b) {
        return a + b;
    }

    static String direct(String s) {
        LEDGER.record(s);
        return s;
    }

    static String indirect(String s) {
        return direct(s + "+");
    }

    public static void main(String[] args) {
        System.out.println(untouched(2, 3));
        direct("one");
        indirect("two");
        Step a = new Recording();
        Step b = new Quiet();
        System.out.println(a.run("x") + b.run("y"));
        Step c = in -> {
            LEDGER.record("lambda step " + in);
            return in + "?";
        };
        System.out.println(c.run("z"));
        Pure p = String::length;
        System.out.println(p.size("four"));
        Service s1 = new Audited();
        Silent s2 = new Silent();
        s1.twice("order");
        s2.twice("order");
        System.out.println(s1.pure(4) + " " + s2.handled);
        Main m = new Main("M");
        m.viaLambda();
        m.viaAnonymous("t").run();
        LEDGER.each(2, e -> LEDGER.record("hook " + e));
        List<String> copy = new ArrayList<>(Ledger.entries());
        System.out.println(copy.size());
        for (String e : copy) {
            System.out.println(e);
        }
        Ledger.clear();
        System.out.println(Ledger.entries().isEmpty());
        System.out.println(Thread.currentThread().getName());
    }
}
