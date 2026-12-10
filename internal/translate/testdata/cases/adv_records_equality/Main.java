package cases.adv_records_equality;

import java.util.HashSet;
import java.util.Set;

// Records: equals and hashCode over components (doubles by bit pattern,
// arrays by identity), a compact constructor that normalises, accessor
// overrides, toString with nested records and nulls.
public class Main {
    record P(double x, double y) {}
    record Arr(int[] a) {}
    record Name(String first, String last) {
        Name {
            first = first == null ? "?" : first.trim();
        }
        public String last() { return last == null ? "none" : last.toUpperCase(); }
    }
    record Pair<A, B>(A a, B b) {}

    public static void main(String[] args) {
        System.out.println(new P(0.0, Double.NaN).equals(new P(-0.0, Double.NaN)) + " " + new P(Double.NaN, 1).equals(new P(Double.NaN, 1)));
        int[] a = {1};
        System.out.println(new Arr(a).equals(new Arr(a)) + " " + new Arr(a).equals(new Arr(new int[]{1})));
        Name n = new Name("  ann ", null);
        System.out.println(n + " " + n.last() + " " + n.equals(new Name("ann", null)));
        Pair<P, Name> pr = new Pair<>(new P(1, 2), null);
        System.out.println(pr + " " + (pr.hashCode() == new Pair<>(new P(1, 2), null).hashCode()));
        Set<Object> set = new HashSet<>();
        set.add(new P(1, 2));
        System.out.println(set.contains(new P(1.0, 2.0)) + " " + new P(1, 2).hashCode());
    }
}
