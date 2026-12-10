package cases.toarray_fidelity;

import java.util.*;
import java.util.function.IntFunction;
import java.util.stream.*;

/** Collection.toArray(T[]), toArray(IntFunction), Stream.toArray(IntFunction). */
public class Main {
    static class Thing { public String toString() { return "thing"; } }

    static void check(String name, Runnable r) {
        try {
            r.run();
        } catch (RuntimeException e) {
            System.out.println(name + ": " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
    }

    @SuppressWarnings({"rawtypes", "unchecked"})
    public static void main(String[] args) {
        // The terminator: a null after the last element of a longer array.
        String[] into = {"x0", "x1", "x2", "x3"};
        String[] res = List.of("a", "b").toArray(into);
        System.out.println((res == into) + " " + Arrays.toString(res) + " " + (res[2] == null) + " " + res[3]);
        Integer[] ints = {7, 7, 7, 7, 7};
        Integer[] ires = new ArrayList<>(List.of(1, 2)).toArray(ints);
        System.out.println((ires == ints) + " " + Arrays.toString(ires));
        Thing[] things = {new Thing(), new Thing(), new Thing()};
        Thing[] tres = new LinkedList<>(List.of(new Thing())).toArray(things);
        System.out.println((tres == things) + " " + Arrays.toString(tres));
        String[] exact = new String[2];
        System.out.println((new HashSet<>(List.of("q", "r")).toArray(exact) == exact) + " " + Arrays.toString(exact).length());
        String[] shorter = new String[1];
        String[] grown = List.of("a", "b", "c").toArray(shorter);
        System.out.println((grown != shorter) + " " + grown.length + " " + Arrays.toString(grown));
        String[] zero = new ArrayDeque<>(List.of("d", "e")).toArray(new String[0]);
        System.out.println(zero.length + " " + Arrays.toString(zero));
        System.out.println(Arrays.toString(new ArrayList<String>().toArray(new String[3])));
        CharSequence[] seqs = new CharSequence[3];
        List.of("a").toArray(seqs);
        System.out.println(Arrays.toString(seqs));
        Object[] objs = new Object[3];
        for (int i = 0; i < objs.length; i++) objs[i] = "z";
        new ArrayList<>(List.of(1)).toArray(objs);
        System.out.println(Arrays.toString(objs));
        check("null-array", () -> new ArrayList<>(List.of(1)).toArray((String[]) null));

        // toArray(IntFunction): the generator is called, once, with 0 by
        // Collection and with the size by Stream.
        int[] calls = {0};
        int[] sum = {0};
        IntFunction<String[]> gen = n -> { calls[0]++; sum[0] += n; return new String[n]; };
        String[] g1 = List.of("p", "q").toArray(gen);
        System.out.println(Arrays.toString(g1) + " calls=" + calls[0] + " sum=" + sum[0]);
        String[] g2 = new ArrayList<>(List.of("p", "q", "r")).toArray(gen);
        System.out.println(Arrays.toString(g2) + " calls=" + calls[0] + " sum=" + sum[0]);
        calls[0] = 0; sum[0] = 0;
        String[] g3 = Stream.of("r", "s", "t").toArray(gen);
        System.out.println(Arrays.toString(g3) + " calls=" + calls[0] + " sum=" + sum[0]);
        // A sized pipeline calls the generator before the elements are
        // pulled, an unsized one after.
        calls[0] = 0;
        List<String> trace = new ArrayList<>();
        IntFunction<String[]> tgen = n -> { trace.add("gen" + n); return new String[n]; };
        Stream.of("a", "b").peek(trace::add).toArray(tgen);
        System.out.println(trace);
        trace.clear();
        Stream.of("a", "b", "c").peek(trace::add).filter(s -> !s.equals("b")).toArray(tgen);
        System.out.println(trace);
        trace.clear();
        Stream.of("a", "b", "c").peek(trace::add).map(String::toUpperCase).sorted().toArray(tgen);
        System.out.println(trace);
        System.out.println(Arrays.toString(IntStream.range(0, 3).boxed().toArray(Integer[]::new)));
        System.out.println(Arrays.toString(Stream.of(1, 2).toArray(Number[]::new)));
        System.out.println(Arrays.toString(Stream.<String>empty().toArray(String[]::new)));
        // Generator misbehaviour.
        check("gen-null-collection", () -> List.of("p").toArray((IntFunction<String[]>) null));
        check("gen-null-stream", () -> Stream.of("a").toArray(null));
        check("gen-null-arraylist", () -> new ArrayList<>(List.of("a")).toArray((IntFunction<String[]>) null));
        check("gen-returns-null", () -> new ArrayList<>(List.of("a")).toArray(n -> null));
        check("gen-short-stream", () -> Stream.of("a", "b").toArray(n -> new String[1]));
        check("gen-short-collection", () -> System.out.println(Arrays.toString(List.of("a", "b").toArray(n -> new String[1]))));
        check("gen-wrong-type", () -> Stream.of("a", "b").toArray(n -> new Integer[n]));

        // Pollution: an Integer in a List<String>.
        List<String> arrayList = new ArrayList<>(List.of("ok"));
        ((List) arrayList).add(1);
        List<String> linked = new LinkedList<>(List.of("ok"));
        ((List) linked).add(1);
        Set<String> hashSet = new HashSet<>();
        ((Set) hashSet).add(1);
        List<String> big = new ArrayList<>(List.of("ok", "ok2"));
        ((List) big).add(new Thing());
        List<Object> immutable3 = List.of("ok", 2, "three");
        List<Object> immutable1 = List.of(2);
        List<Object> immutable2 = List.of("ok", 2);
        check("ase-arraylist", () -> arrayList.toArray(new String[0]));
        check("ase-arraylist-fit", () -> arrayList.toArray(new String[2]));
        check("ase-arraylist-big", () -> arrayList.toArray(new String[5]));
        check("ase-linkedlist", () -> linked.toArray(new String[0]));
        check("ase-hashset", () -> hashSet.toArray(new String[0]));
        check("ase-thing", () -> big.toArray(new String[0]));
        check("ase-immutable3", () -> immutable3.toArray(new String[0]));
        check("ase-immutable1", () -> immutable1.toArray(new String[0]));
        check("ase-immutable2", () -> immutable2.toArray(new String[0]));
        check("ase-stream", () -> Stream.of("a", 1).toArray(String[]::new));
        check("ase-stream-gen", () -> arrayList.toArray(String[]::new));
        check("ase-stream-sized", () -> ((List<Object>) (List) arrayList).stream().toArray(String[]::new));
        check("ase-stream-unsized", () -> Stream.of("a", 1, "b").filter(x -> true).toArray(String[]::new));
        check("ase-integer-array", () -> immutable3.toArray(new Integer[0]));
    }
}
