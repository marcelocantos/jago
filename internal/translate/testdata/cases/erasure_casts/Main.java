package cases.erasure_casts;

import java.util.*;
import java.util.function.*;

/**
 * Casts javac inserts under erasure, on a polluted list (an Integer in
 * a List<String>): every context in which the JVM throws a
 * ClassCastException, and those in which it does not.
 */
public class Main {
    static class Box<T> {
        T val;
        Box(T v) { this.val = v; }
        T get() { return val; }
        void set(T v) { this.val = v; }
    }

    static class Pair<A, B> {
        final A a; final B b;
        Pair(A a, B b) { this.a = a; this.b = b; }
        A first() { return a; }
    }

    static class Thing { }

    static <T> T identity(T x) { return x; }
    static <T> T second(T x, T y) { return y; }
    static <T extends Comparable<T>> T cmp(T x) { return x; }
    static void consumeString(String s) { System.out.println("consumed:" + s); }
    static void consumeObject(Object s) { System.out.println("consumedObject:" + s); }
    static void consumeCs(CharSequence s) { System.out.println("consumedCs:" + s); }
    static String retString(List<String> l) { return l.get(1); }
    static Object retObject(List<String> l) { return l.get(1); }
    static Comparable<?> retComparable(List<String> l) { return l.get(1); }
    static <T> T retGeneric(List<T> l) { return l.get(1); }

    static void check(String name, Runnable r) {
        try {
            r.run();
            System.out.println(name + ": no exception");
        } catch (RuntimeException e) {
            System.out.println(name + ": " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
    }

    @SuppressWarnings({"rawtypes", "unchecked"})
    public static void main(String[] args) {
        List<String> sl = new ArrayList<>();
        sl.add("ok");
        List raw = sl;
        raw.add(Integer.valueOf(123));
        List<String> ol = new ArrayList<>();
        ol.add("ok");
        ((List) ol).add(new Thing());
        boolean flag = args.length == 0;

        check("foreach", () -> { for (String s : sl) System.out.println("foreach:" + s); });
        check("receiver", () -> System.out.println(sl.get(1).length()));
        check("receiver-equals", () -> System.out.println(sl.get(1).equals("x")));
        check("arg-String", () -> consumeString(sl.get(1)));
        check("arg-Object", () -> consumeObject(sl.get(1)));
        check("arg-CharSequence", () -> consumeCs(sl.get(1)));
        check("local-String", () -> { String s = sl.get(1); System.out.println("s=" + s); });
        check("local-Object", () -> { Object s = sl.get(1); System.out.println("o=" + s); });
        check("local-Comparable", () -> { Comparable<?> s = ol.get(1); System.out.println("c=" + s); });
        check("local-CharSequence", () -> { CharSequence s = sl.get(1); System.out.println("cs=" + s); });
        check("local-var", () -> { var s = sl.get(1); System.out.println("v=" + s); });
        check("assign-Object", () -> { Object s; s = sl.get(1); System.out.println("a=" + s); });
        check("identity-Object", () -> { Object o = identity(sl.get(1)); System.out.println("id=" + o); });
        check("identity-explicit", () -> { String o = Main.<String>identity(sl.get(1)); System.out.println("id=" + o); });
        check("identity-Object-explicit", () -> { Object o = Main.<Object>identity(sl.get(1)); System.out.println("id=" + o); });
        check("second", () -> { Object o = second("a", sl.get(1)); System.out.println("second=" + o); });
        check("cmp", () -> { Object o = cmp(sl.get(1)); System.out.println("cmp=" + o); });
        check("concat", () -> System.out.println("x" + sl.get(1)));
        check("concat-left", () -> System.out.println(sl.get(1) + "x"));
        check("concat-plus-eq", () -> { String t = "q"; t += sl.get(1); System.out.println(t); });
        check("ternary-Object", () -> { Object o = flag ? sl.get(1) : "z"; System.out.println("t=" + o); });
        check("ternary-String", () -> { String o = flag ? sl.get(1) : "z"; System.out.println("t=" + o); });
        check("return-String", () -> System.out.println(retString(sl)));
        check("return-Object", () -> System.out.println(retObject(sl)));
        check("return-Comparable", () -> System.out.println(retComparable(ol)));
        check("return-generic", () -> { Object o = retGeneric(sl); System.out.println("rg=" + o); });
        check("return-generic-String", () -> { String o = retGeneric(sl); System.out.println("rg=" + o); });
        check("new-Box", () -> { Box<String> b = new Box<>(sl.get(1)); System.out.println("nb=" + b.val); });
        check("new-Pair", () -> { Pair<String, String> p = new Pair<>(sl.get(0), sl.get(1)); System.out.println("np=" + p.a); });
        check("list-add", () -> { List<String> o = new ArrayList<>(); o.add(sl.get(1)); System.out.println(o.size()); });
        check("list-add-raw", () -> { List<Object> o = new ArrayList<>(); o.add(sl.get(1)); System.out.println(o.size()); });
        check("map-put", () -> { Map<String, Integer> m = new HashMap<>(); m.put(sl.get(1), 1); System.out.println(m.size()); });
        check("optional-of", () -> { Optional<String> o = Optional.of(sl.get(1)); System.out.println("opt"); });
        check("requireNonNull", () -> { Object o = Objects.requireNonNull(sl.get(1)); System.out.println("rnn=" + o); });
        check("println-String", () -> System.out.println(sl.get(1)));
        check("valueOf", () -> System.out.println(String.valueOf(sl.get(1))));
        check("format-varargs", () -> System.out.println(String.format("%s", sl.get(1))));
        check("cast-Object", () -> { Object o = (Object) sl.get(1); System.out.println("co=" + o); });
        check("cast-String", () -> { Object o = (String) (Object) sl.get(1); System.out.println("cs=" + o); });
        check("string-switch", () -> { switch (sl.get(1)) { case "a": System.out.println("a"); break; default: System.out.println("dflt"); } });
        check("synchronized", () -> { synchronized (sl.get(1)) { System.out.println("sync"); } });
        check("null-test", () -> System.out.println(sl.get(1) == null));
        check("instanceof", () -> System.out.println(sl.get(1) instanceof CharSequence));
        check("hashCode", () -> System.out.println(sl.get(1).hashCode()));
        check("toString", () -> System.out.println(sl.get(1).toString()));

        Box<String> bs = new Box<>("hi");
        Box rawBox = bs;
        rawBox.val = Integer.valueOf(7);
        check("field-String", () -> { String x = bs.val; System.out.println("f=" + x); });
        check("field-Object", () -> { Object x = bs.val; System.out.println("f=" + x); });
        check("field-arg", () -> consumeString(bs.val));
        check("field-arg-Object", () -> consumeObject(bs.val));
        check("field-recv", () -> System.out.println(bs.val.length()));
        check("method-String", () -> { String x = bs.get(); System.out.println("m=" + x); });
        check("method-Object", () -> { Object x = bs.get(); System.out.println("m=" + x); });
        check("method-arg", () -> consumeString(bs.get()));
        check("field-set", () -> { Box<String> b2 = new Box<>("q"); b2.set(bs.val); System.out.println("set"); });
        check("field-assign", () -> { Box<String> b2 = new Box<>("q"); b2.val = bs.get(); System.out.println("assign"); });

        // Wildcards and bounded type variables.
        List<? extends CharSequence> wl = sl;
        check("wildcard-CharSequence", () -> { CharSequence c = wl.get(1); System.out.println("w=" + c); });
        check("wildcard-Object", () -> { Object c = wl.get(1); System.out.println("w=" + c); });
        check("wildcard-len", () -> System.out.println(wl.get(1).length()));
        // A different generic return: Map values, iterator, array of generics.
        Map<String, String> sm = new HashMap<>();
        ((Map) sm).put("k", 5);
        check("map-get-String", () -> { String v = sm.get("k"); System.out.println("mv=" + v); });
        check("map-get-Object", () -> { Object v = sm.get("k"); System.out.println("mv=" + v); });
        check("map-getOrDefault", () -> { String v = sm.getOrDefault("k", "d"); System.out.println("mv=" + v); });
        check("map-values-foreach", () -> { for (String v : sm.values()) System.out.println("mv=" + v); });
        check("map-entry", () -> { for (Map.Entry<String, String> e : sm.entrySet()) System.out.println("me=" + e.getValue().length()); });
        check("iterator-next", () -> { Iterator<String> it = sl.iterator(); it.next(); String s = it.next(); System.out.println("it=" + s); });
        check("iterator-next-Object", () -> { Iterator<String> it = sl.iterator(); it.next(); Object s = it.next(); System.out.println("it=" + s); });
        // Interaction of boxes.
        List<Integer> il = new ArrayList<>();
        ((List) il).add("not an int");
        check("unbox", () -> { int i = il.get(0); System.out.println(i); });
        check("unbox-arith", () -> System.out.println(il.get(0) + 1));
        check("unbox-Object", () -> { Object o = il.get(0); System.out.println("o=" + o); });
        check("unbox-Number", () -> { Number o = il.get(0); System.out.println("o=" + o); });
        check("unbox-Integer", () -> { Integer o = il.get(0); System.out.println("o=" + o); });
        check("unbox-compare", () -> System.out.println(il.get(0) == 5));
        check("unbox-intValue", () -> System.out.println(il.get(0).intValue()));
        // Functional interfaces.
        Supplier<String> sup = () -> sl.get(1);
        check("supplier-String", () -> { String s = sup.get(); System.out.println("sup=" + s); });
        check("supplier-Object", () -> { Object s = sup.get(); System.out.println("sup=" + s); });
        Function<String, Integer> fn = s -> s.length();
        Function rawFn = fn;
        check("function-raw", () -> System.out.println(rawFn.apply(Integer.valueOf(1))));
        Consumer<String> cons = s -> System.out.println("consume:" + s.length());
        Consumer rawCons = cons;
        check("consumer-raw", () -> rawCons.accept(Integer.valueOf(1)));
        check("stream-map", () -> sl.stream().map(String::length).forEach(System.out::println));
        check("stream-collect", () -> { List<String> c = new ArrayList<>(sl); String s = c.get(1); System.out.println("coll=" + s); });
        check("stream-toList", () -> { String s = sl.stream().toList().get(1); System.out.println("tl=" + s); });
        check("sort", () -> { List<String> c = new ArrayList<>(sl); Collections.sort(c); System.out.println(c); });
        check("generic-method-ret-String", () -> { String s = identity(sl).get(1); System.out.println(s); });

        // Method references: the metafactory casts to the instantiated types.
        check("mref-static-String", () -> sl.forEach(Main::consumeString));
        check("mref-static-Object", () -> sl.forEach(Main::consumeObject));
        check("mref-println", () -> sl.forEach(System.out::println));
        check("mref-println-Object", () -> { Consumer<Object> c2 = System.out::println; sl.forEach(c2); });
        check("mref-map-length", () -> System.out.println(sl.stream().map(String::length).count()));
        check("mref-bound", () -> { Function<String, Integer> f3 = "abc"::indexOf; Function rawF3 = f3; System.out.println(rawF3.apply(Integer.valueOf(9))); });
        check("mref-ctor", () -> { Function<String, StringBuilder> f3 = StringBuilder::new; Function rawF3 = f3; System.out.println(rawF3.apply(Integer.valueOf(9))); });
        check("mref-supplier-result", () -> { Supplier<String> s3 = () -> "x"; Supplier rs3 = s3; System.out.println(rs3.get()); });
        check("mref-comparator", () -> { List<String> c3 = new ArrayList<>(sl); c3.sort(String::compareTo); System.out.println(c3); });
        check("mref-comparator-lambda", () -> { List<String> c3 = new ArrayList<>(sl); c3.sort((a, b) -> a.length() - b.length()); System.out.println(c3); });
        check("stream-sorted", () -> System.out.println(sl.stream().sorted().count()));
        check("stream-filter-lambda", () -> System.out.println(sl.stream().filter(x -> x.length() > 1).count()));
        check("stream-collect-joining", () -> System.out.println(sl.stream().collect(java.util.stream.Collectors.joining(","))));

        // More contexts.
        check("concat-box", () -> System.out.println("x" + il.get(0)));
        check("concat-cs", () -> { List<CharSequence> cl = new ArrayList<>(); ((List) cl).add(Integer.valueOf(3)); System.out.println("x" + cl.get(0)); });
        check("concat-three", () -> System.out.println(sl.get(0) + "-" + sl.get(1) + "-"));
        check("array-index", () -> { int[] arr = {1, 2, 3}; System.out.println(arr[il.get(0)]); });
        check("ternary-null", () -> { String o = flag ? sl.get(1) : null; System.out.println("tn=" + o); });
        check("ternary-box", () -> { int o = flag ? il.get(0) : 0; System.out.println("tb=" + o); });
        check("aslist-varargs", () -> { List<String> o = Arrays.asList(sl.get(1), "x"); System.out.println("al=" + o.size()); });
        check("listof-varargs", () -> { List<String> o = List.of(sl.get(1)); System.out.println("lo=" + o.size()); });
        check("join-varargs", () -> System.out.println(String.join(",", sl.get(1), "x")));
        check("chain", () -> { Object o = identity(identity(sl.get(1))); System.out.println("ch=" + o); });
        check("sb-ctor", () -> System.out.println(new StringBuilder(sl.get(1)).length()));
        check("pair-first", () -> { Pair<String, Integer> p = new Pair<>("a", 1); Object o = p.first(); System.out.println("pf=" + o); });
        check("polluted-pair", () -> { Pair raw2 = new Pair("a", 1); Pair<Integer, String> p = raw2; Object o = p.first(); System.out.println("pp=" + o); });
        check("polluted-pair-String", () -> { Pair raw2 = new Pair("a", 1); Pair<Integer, String> p = raw2; String o = p.b; System.out.println("pp=" + o); });
        check("polluted-pair-recv", () -> { Pair raw2 = new Pair("a", 1); Pair<Integer, String> p = raw2; System.out.println(p.first().intValue()); });
        check("iterable-for", () -> { Iterable<String> it = sl; for (Object o : it) System.out.println("it:" + o); });
        check("iterable-for-String", () -> { Iterable<String> it = sl; for (String o : it) System.out.println("it:" + o); });
        check("entry-getKey", () -> { Map<String, String> m2 = new HashMap<>(); ((Map) m2).put(Integer.valueOf(1), "v"); for (String k : m2.keySet()) System.out.println("k=" + k); });
        check("entry-Object", () -> { Map<String, String> m2 = new HashMap<>(); ((Map) m2).put(Integer.valueOf(1), "v"); for (Object k : m2.keySet()) System.out.println("k=" + k); });
        check("method-ref-supplier", () -> { Supplier<String> s2 = sl::toString; System.out.println(s2.get().length()); });
        check("lambda-block-return", () -> { Supplier<String> s2 = () -> { return sl.get(1); }; Object o = s2.get(); System.out.println("lb=" + o); });
        check("lambda-function-result", () -> { Function<Integer, String> f2 = i -> sl.get(i); Object o = f2.apply(1); System.out.println("lf=" + o); });
        check("lambda-function-ok", () -> { Function<Integer, Object> f2 = i -> sl.get(i); Object o = f2.apply(1); System.out.println("lf=" + o); });
        check("lambda-callable", () -> { java.util.concurrent.Callable<String> c2 = () -> sl.get(1); try { Object o = c2.call(); System.out.println("lc=" + o); } catch (RuntimeException e) { throw e; } catch (Exception e) { throw new IllegalStateException(e); } });
        check("anon-class", () -> { Supplier<String> s2 = new Supplier<String>() { public String get() { return sl.get(1); } }; Object o = s2.get(); System.out.println("an=" + o); });
    }
}
