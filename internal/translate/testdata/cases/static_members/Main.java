package cases.static_members;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static int counter;
    static final int MAX = 3;
    static final String PREFIX = "id-";
    static final List<String> registry = new ArrayList<>();
    static String lastCreated = "none";

    final String id;

    Main() {
        counter++;
        id = PREFIX + counter;
        registry.add(id);
        lastCreated = id;
    }

    static Main create() {
        if (counter >= MAX) {
            throw new IllegalStateException("limit " + MAX + " reached");
        }
        return new Main();
    }

    static class Util {
        static final double RATE = 0.2;
        private static int calls;

        private Util() {
        }

        static double withTax(double amount) {
            calls++;
            return amount * (1 + RATE);
        }

        static int calls() {
            return calls;
        }

        static <T> T firstOr(List<T> list, T fallback) {
            return list.isEmpty() ? fallback : list.get(0);
        }
    }

    static class Counter {
        static int instances;
        static int total;
        int own;

        Counter() {
            instances++;
        }

        void add(int n) {
            own += n;
            total += n;
            Counter.total += 0;
        }

        static void reset() {
            total = 0;
        }
    }

    static class Parent {
        static String name = "parent";
        static int shared = 1;

        static String who() {
            return "Parent.who";
        }
    }

    static class Child extends Parent {
        static String name = "child";

        static String who() {
            return "Child.who";
        }

        static String both() {
            return name + "/" + Parent.name + "/" + shared++;
        }
    }

    interface Limits {
        int LOW = 1;
        int HIGH = LOW * 100;
        String LABEL = "limits[" + LOW + ".." + HIGH + "]";
    }

    static class UsesLimits implements Limits {
        int span() {
            return HIGH - LOW;
        }
    }

    public static void main(String[] args) {
        Main a = create();
        Main b = Main.create();
        Main c = create();
        System.out.println(a.id + b.id + c.id + " " + counter + " " + Main.counter + " " + registry + " " + lastCreated + " " + MAX + PREFIX);
        try {
            create();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage() + " " + counter);
        }
        System.out.println(Util.withTax(100) + " " + Util.withTax(0.5) + " " + Util.calls() + " " + Util.RATE + " " + Util.firstOr(List.of(), "fallback") + Util.firstOr(List.of(7), 0) + " " + Util.<String>firstOr(new ArrayList<>(), null));
        Counter x = new Counter(), y = new Counter();
        x.add(5);
        y.add(7);
        x.add(1);
        Counter none = null;
        System.out.println(x.own + " " + y.own + " " + Counter.total + " " + Counter.instances + " " + x.total + " " + none.total + " " + none.instances);
        Counter.reset();
        System.out.println(Counter.total + " " + Parent.name + Child.name + " " + Parent.who() + Child.who() + " " + Child.both() + " " + Child.both() + " " + Parent.shared + Child.shared + " " + Limits.LABEL + " " + UsesLimits.HIGH + " " + new UsesLimits().span() + " " + Limits.LOW);
        int counter = 99;
        int MAX = -1;
        System.out.println(counter + " " + Main.counter + " " + MAX + " " + Main.MAX + " " + Integer.MAX_VALUE + " " + Math.PI + " " + Boolean.TRUE + " " + String.valueOf(Character.MAX_VALUE + 0) + " " + Long.SIZE + Byte.MIN_VALUE);
    }
}
