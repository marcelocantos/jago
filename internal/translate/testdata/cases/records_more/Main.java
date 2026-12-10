package cases.records_more;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;

public class Main {
    record Money(long cents, String currency) implements Comparable<Money> {
        static final Money ZERO = new Money(0, "USD");
        static int created;

        Money {
            Objects.requireNonNull(currency, "currency");
            if (cents < 0) {
                throw new IllegalArgumentException("negative: " + cents);
            }
            currency = currency.toUpperCase();
            created++;
        }

        Money(long cents) {
            this(cents, "usd");
        }

        static Money of(double amount) {
            return new Money(Math.round(amount * 100));
        }

        Money plus(Money other) {
            if (!currency.equals(other.currency)) {
                throw new IllegalArgumentException(currency + " vs " + other.currency);
            }
            return new Money(cents + other.cents, currency);
        }

        @Override
        public int compareTo(Money o) {
            return Long.compare(cents, o.cents);
        }

        @Override
        public String toString() {
            return String.format("%d.%02d %s", cents / 100, cents % 100, currency);
        }
    }

    record Range(int lo, int hi) {
        Range(int lo, int hi) {
            if (lo > hi) {
                int t = lo;
                lo = hi;
                hi = t;
            }
            this.lo = lo;
            this.hi = hi;
        }

        int length() {
            return hi - lo;
        }

        boolean contains(int x) {
            return x >= lo && x < hi;
        }
    }

    record Line(Range x, Range y, String label, double weight, float f, boolean on, char c, List<String> tags, int[] raw) {
    }

    record Wrapper<T>(T value, List<T> history) {
        Wrapper<T> with(T next) {
            List<T> h = new ArrayList<>(history);
            h.add(value);
            return new Wrapper<>(next, h);
        }
    }

    interface Named {
        String name();

        default String shout() {
            return name().toUpperCase() + "!";
        }
    }

    record Person(String name, int age) implements Named {
        @Override
        public String name() {
            return name == null ? "anon" : name;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Person p && Objects.equals(p.name, name);
        }

        @Override
        public int hashCode() {
            return Objects.hashCode(name);
        }
    }

    record Empty() {
    }

    public static void main(String[] args) {
        Money a = new Money(1050, "usd");
        Money b = Money.of(2.345);
        System.out.println(a + " " + b + " " + a.plus(b) + " " + a.currency() + " " + a.cents() + " " + a.equals(new Money(1050)) + " " + (a.hashCode() == new Money(1050, "USD").hashCode()) + " " + a.compareTo(b) + " " + Money.ZERO + " " + Money.created + " " + a.equals(null) + a.equals("1050"));
        for (String op : new String[] {"negative", "null", "mixed"}) {
            try {
                switch (op) {
                    case "negative" -> new Money(-1);
                    case "null" -> new Money(1, null);
                    default -> a.plus(new Money(1, "eur"));
                }
            } catch (IllegalArgumentException | NullPointerException e) {
                System.out.println(op + ": " + e.getMessage());
            }
        }
        Range r = new Range(9, 3);
        int[] raw = {1, 2};
        Line line = new Line(r, new Range(0, 0), "l", 1.5, 2.5f, true, 'c', List.of("t"), raw);
        Line same = new Line(new Range(3, 9), new Range(0, 0), "l", 1.5, 2.5f, true, 'c', List.of("t"), raw);
        Line other = new Line(r, new Range(0, 0), "l", 1.5, 2.5f, true, 'c', List.of("t"), new int[] {1, 2});
        System.out.println(r + " " + r.length() + r.contains(3) + r.contains(9) + " " + r.equals(new Range(3, 9)) + " " + r.hashCode() + " " + new Range(0, 0).hashCode() + " " + line.equals(same) + " " + line.equals(other) + " " + (line.hashCode() == same.hashCode()) + " " + line.toString().replaceAll("\\[I@[0-9a-f]+", "[I@?") + " " + line.x().lo() + line.tags().get(0) + line.raw()[1] + line.on() + line.c());
        Line nan1 = new Line(null, null, null, Double.NaN, -0.0f, false, 'x', null, null);
        Line nan2 = new Line(null, null, null, Double.NaN, 0.0f, false, 'x', null, null);
        Line nan3 = new Line(null, null, null, Double.NaN, -0.0f, false, 'x', null, null);
        System.out.println(nan1.equals(nan2) + " " + nan1.equals(nan3) + " " + nan1 + " " + (nan1.hashCode() == nan3.hashCode()) + " " + new Empty() + " " + new Empty().equals(new Empty()) + " " + new Empty().hashCode());
        Wrapper<String> w = new Wrapper<>("v1", List.of()).with("v2").with("v3");
        Wrapper<Integer> wi = new Wrapper<>(1, new ArrayList<>());
        wi.history().add(0);
        Person p1 = new Person("ann", 30), p2 = new Person("ann", 31), p3 = new Person(null, 0);
        Set<Person> people = new HashSet<>(Arrays.asList(p1, p2, p3));
        Map<Range, String> byRange = new HashMap<>();
        byRange.put(new Range(1, 5), "a");
        byRange.put(new Range(5, 1), "b");
        Named named = p3;
        System.out.println(w + " " + w.value() + w.history().size() + " " + wi + " " + people.size() + " " + p1.equals(p2) + " " + p3.name() + " " + named.shout() + " " + p1 + " " + byRange + " " + (p1 instanceof Record) + " " + p1.getClass().isRecord() + " " + Money.class.getSimpleName());
    }
}
