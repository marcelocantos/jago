package cases.dec_d1_generics_cce;

import java.util.*;
import java.util.function.*;

public class Main {
    static class Box<T> {
        T val;
        Box(T v) { this.val = v; }
        T get() { return val; }
    }

    static <T> T identity(T x) { return x; }

    static void consumeString(String s) {
        System.out.println("consumed:" + s);
    }

    @SuppressWarnings({"rawtypes", "unchecked"})
    public static void main(String[] args) {
        List<String> sl = new ArrayList<>();
        sl.add("ok");
        List raw = sl;
        raw.add(Integer.valueOf(123));

        // 1. for-each over polluted List<String> -> CCE on 2nd element
        try {
            for (String s : sl) {
                System.out.println("foreach:" + s);
            }
        } catch (ClassCastException e) {
            System.out.println("foreach CCE: " + e.getClass().getSimpleName());
        }

        // 2. Direct method call on polluted get(1).length()
        try {
            int n = sl.get(1).length();
            System.out.println("ERROR len=" + n);
        } catch (ClassCastException e) {
            System.out.println("direct-call CCE: " + e.getClass().getSimpleName());
        }

        // 3. Passing polluted sl.get(1) to method taking String
        try {
            consumeString(sl.get(1));
        } catch (ClassCastException e) {
            System.out.println("arg CCE: " + e.getClass().getSimpleName());
        }

        // 4. Generic Box<String> field read after raw write
        Box<String> bs = new Box<>("hi");
        Box rawBox = bs;
        rawBox.val = Integer.valueOf(7);
        try {
            String x = bs.val;
            System.out.println("ERROR field=" + x);
        } catch (ClassCastException e) {
            System.out.println("field-read CCE: " + e.getClass().getSimpleName());
        }
        try {
            String x = bs.get();
            System.out.println("ERROR method=" + x);
        } catch (ClassCastException e) {
            System.out.println("method-read CCE: " + e.getClass().getSimpleName());
        }

        // 5. Generic method identity(T) with polluted List<String> element -> assigned to Object (NO CCE!) vs String (CCE!)
        Object okObj = identity(sl.get(1));
        System.out.println("identity->Object ok: " + okObj);
        try {
            String badStr = Main.<String>identity(sl.get(1));
            System.out.println("ERROR id=" + badStr);
        } catch (ClassCastException e) {
            System.out.println("identity->String CCE: " + e.getClass().getSimpleName());
        }

        // 6. Consumer<String> lambda invoked via raw Consumer
        Consumer<String> cs = s -> System.out.println("lambda:" + s.length());
        Consumer rawC = cs;
        try {
            rawC.accept(Integer.valueOf(99));
        } catch (ClassCastException e) {
            System.out.println("lambda-raw CCE: " + e.getClass().getSimpleName());
        }

        // 7. Stream map on polluted list
        try {
            sl.stream().map(String::length).forEach(System.out::println);
        } catch (ClassCastException e) {
            System.out.println("stream CCE: " + e.getClass().getSimpleName());
        }
    }
}
