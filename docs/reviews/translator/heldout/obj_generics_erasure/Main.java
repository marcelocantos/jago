package cases.obj_generics_erasure;

import java.util.*;

public class Main {
    interface Holder<T> {
        T get();
        void set(T v);
    }

    static class BaseHolder<T> implements Holder<T> {
        T val;
        BaseHolder(T v) { this.val = v; }
        @Override public T get() { return val; }
        @Override public void set(T v) { this.val = v; }
    }

    static class NumberHolder<N extends Number & Comparable<N>> extends BaseHolder<N> {
        NumberHolder(N v) { super(v); }
        @Override public N get() { return super.get(); }
        @Override public void set(N v) { super.set(v); }
        int cmp(N other) { return val.compareTo(other); }
    }

    static class IntHolder extends NumberHolder<Integer> {
        IntHolder(Integer v) { super(v); }
        @Override public Integer get() { return super.get() + 1; }
        @Override public void set(Integer v) { super.set(v * 2); }
    }

    static <T extends Comparable<T>> T maxOf(List<? extends T> list) {
        T best = list.get(0);
        for (int i = 1; i < list.size(); i++) {
            T cur = list.get(i);
            if (cur.compareTo(best) > 0) best = cur;
        }
        return best;
    }

    static void addAllNums(List<? super Integer> dst, List<? extends Integer> src) {
        for (Integer x : src) dst.add(x);
    }

    @SuppressWarnings({"rawtypes", "unchecked"})
    public static void main(String[] args) {
        // Bounded generic method & wildcards
        System.out.println("max=" + maxOf(Arrays.asList("apple", "pear", "banana")));
        List<Number> dst = new ArrayList<>();
        addAllNums(dst, Arrays.asList(10, 20, 30));
        System.out.println("dst=" + dst);

        // Multi-level generic bridge methods
        IntHolder ih = new IntHolder(5);
        Holder rawH = ih;
        rawH.set(7); // bridge method multiplies by 2!
        System.out.println("bridge get=" + rawH.get() + " typed=" + ih.get() + " cmp=" + ih.cmp(10));

        // Bridge method CCE when wrong type passed through raw Holder
        try {
            rawH.set("not-an-int");
            System.out.println("ERROR: bridge did not throw");
        } catch (ClassCastException e) {
            System.out.println("bridge CCE: " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }

        // Heap pollution: inserting Integer into List<String> via raw List MUST succeed,
        // and reading it back as String MUST throw ClassCastException at the read site!
        List<String> slist = new ArrayList<>();
        slist.add("ok");
        List raw = slist;
        raw.add(Integer.valueOf(42));
        System.out.println("polluted size=" + slist.size() + " elem0=" + slist.get(0));
        try {
            String s = slist.get(1);
            System.out.println("ERROR: polluted read did not throw: " + s);
        } catch (ClassCastException e) {
            System.out.println("polluted CCE: " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }

        // Generic read without assignment to String: System.out.println(slist.get(1))
        // javac does NOT insert String checkcast when parameter is Object, only when String!
        Object o = slist.get(1);
        System.out.println("asObject=" + o);
    }
}
