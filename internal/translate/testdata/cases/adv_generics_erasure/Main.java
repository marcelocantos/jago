package cases.adv_generics_erasure;

import java.util.ArrayList;
import java.util.List;

// Erasure: the casts javac inserts fail where the value is used, not where
// it was stored; a generic method's T[] is Object[]; bridge methods; raw
// types and heap pollution.
public class Main {
    static class Box<T extends Comparable<T>> {
        T v;
        Box(T v) { this.v = v; }
        T get() { return v; }
        int cmp(T o) { return v.compareTo(o); }
    }
    interface Getter<T> { T get(); }
    static class StrGetter implements Getter<String> { public String get() { return "bridged"; } }

    @SuppressWarnings({"unchecked", "rawtypes"})
    public static void main(String[] args) {
        List raw = new ArrayList();
        raw.add(42);
        List<String> strs = raw;
        Object first = strs.get(0);
        System.out.println("stored " + first);
        try { String s = strs.get(0); System.out.println(s); } catch (ClassCastException e) { System.out.println("CCE on use"); }
        try { System.out.println(strs.get(0).length()); } catch (ClassCastException e) { System.out.println("CCE on call"); }
        Box<Integer> b = new Box<>(5);
        System.out.println(b.cmp(3) + " " + b.get());
        Box rawBox = b;
        try { rawBox.cmp("x"); } catch (ClassCastException e) { System.out.println("CCE in compareTo"); }
        Getter<String> g = new StrGetter();
        Getter rg = g;
        System.out.println(g.get() + " " + rg.get());
        List<? extends Number> nums = List.of(1, 2.5);
        double sum = 0;
        for (Number n : nums) sum += n.doubleValue();
        System.out.println(sum);
    }
}
