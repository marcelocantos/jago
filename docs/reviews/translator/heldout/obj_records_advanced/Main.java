package cases.obj_records_advanced;

import java.util.*;

public class Main {
    record Range(int lo, int hi) {
        Range {
            if (lo > hi) throw new IllegalArgumentException("lo > hi: " + lo + " > " + hi);
        }
        @Override public int lo() { return lo; }
        int span() { return hi - lo; }
    }

    record Named(String name, double score) {
        Named {
            name = name == null ? null : name.trim();
        }
    }

    record Box<T>(T value) {}

    record Outer(Named n, Range r) {}

    public static void main(String[] args) {
        Range r1 = new Range(1, 5);
        Range r2 = new Range(1, 5);
        System.out.println("r1=" + r1 + " eq=" + r1.equals(r2) + " hash=" + (r1.hashCode() == r2.hashCode()) + " span=" + r1.span());
        try {
            new Range(10, 5);
        } catch (IllegalArgumentException e) {
            System.out.println("compact threw: " + e.getMessage());
        }

        // Null, -0.0, 0.0, NaN in record equals/hashCode!
        Named nNull1 = new Named(null, 0.0);
        Named nNull2 = new Named(null, -0.0);
        Named nNan1 = new Named("  x ", Double.NaN);
        Named nNan2 = new Named("x", Double.NaN);
        System.out.println("nNull eq(-0.0 vs 0.0): " + nNull1.equals(nNull2) + " hashEq=" + (nNull1.hashCode() == nNull2.hashCode()));
        System.out.println("nNan eq(NaN vs NaN): " + nNan1.equals(nNan2) + " hashEq=" + (nNan1.hashCode() == nNan2.hashCode()) + " str=" + nNan1);

        // Nested records as HashMap keys and HashSet elements
        Map<Outer, String> map = new HashMap<>();
        Outer o1 = new Outer(new Named(" a ", 1.0), new Range(0, 10));
        Outer o2 = new Outer(new Named("a", 1.0), new Range(0, 10));
        Outer o3 = new Outer(new Named("b", 2.0), new Range(1, 2));
        map.put(o1, "v1");
        map.put(o3, "v3");
        System.out.println("map get(o2)=" + map.get(o2) + " size=" + map.size());

        Set<Outer> set = new HashSet<>();
        set.add(o1);
        set.add(o2);
        System.out.println("set size=" + set.size());

        // Generic record
        Box<String> bs = new Box<>("hello");
        System.out.println("box=" + bs + " val=" + bs.value().toUpperCase());
    }
}
