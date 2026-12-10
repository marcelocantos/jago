package cases.pack_callbacks;

import fakepack.Extractor;
import fakepack.Ledger;
import fakepack.Visitor;
import java.util.List;

public class Main {
    static final Ledger LEDGER = new Ledger("cb");

    // A named class implementing the framework's callback interface.
    static class Lengths implements Visitor<Integer> {
        int calls;

        @Override
        public Integer visit(String key, int n) {
            calls++;
            LEDGER.record("visit " + key);
            return n * 10;
        }
    }

    // A class extending the framework's abstract base class.
    static class Upper extends Extractor<String> {
        final String tag;

        Upper(String tag) {
            this.tag = tag;
        }

        @Override
        protected String mapKey(String key) {
            LEDGER.record("map " + key);
            return tag + key.toUpperCase();
        }

        @Override
        protected boolean keep(String value) {
            return !value.endsWith("1");
        }
    }

    // One that keeps the base class's keep().
    static class Plain extends Extractor<Integer> {
        @Override
        protected Integer mapKey(String key) {
            return key.length();
        }
    }

    static String describe(String key, int n) {
        return key + "#" + n;
    }

    String instanceDescribe(String key, int n) {
        return "<" + key + n + ">";
    }

    public static void main(String[] args) {
        Lengths lengths = new Lengths();
        System.out.println(LEDGER.walk(lengths, "a", "bcd", "") + " " + lengths.calls);
        // A lambda, a static and a bound method reference.
        System.out.println(LEDGER.walk((key, n) -> key + n, "x", "yz"));
        System.out.println(LEDGER.walk(Main::describe, "p", "qr"));
        System.out.println(LEDGER.walk(new Main()::instanceDescribe, "s"));
        // A lambda whose body needs the thread.
        System.out.println(LEDGER.walk((key, n) -> {
            LEDGER.record("lambda " + key);
            return n;
        }, "one", "three"));
        // An anonymous class.
        Visitor<String> anon = new Visitor<>() {
            @Override
            public String visit(String key, int n) {
                LEDGER.record("anon " + key);
                return key.repeat(n);
            }
        };
        System.out.println(LEDGER.walk(anon, "ab") + " " + anon.visit("z", 3));

        Upper upper = new Upper("!");
        List<List<String>> extracted = LEDGER.walk(upper, "ab", "c");
        System.out.println(extracted + " " + upper.visit("k", 3));
        Extractor<Integer> plain = new Plain();
        Visitor<List<Integer>> asVisitor = plain;
        System.out.println(LEDGER.walk(plain, "xyz") + " " + asVisitor.visit("q", 2) + " " + (asVisitor instanceof Extractor) + " " + (anon instanceof Extractor));
        System.out.println(LEDGER.entries());
        try {
            LEDGER.walk(null, "a");
        } catch (NullPointerException e) {
            System.out.println("null visitor");
        }
    }
}
