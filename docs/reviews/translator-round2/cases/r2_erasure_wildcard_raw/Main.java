package cases.r2_erasure_wildcard_raw;

import java.util.ArrayList;
import java.util.List;

/** Wildcard and raw reads, including a cast the programmer wrote. */
public class Main {
    static class Box<T> {
        T v;
        Box(T v) { this.v = v; }
        T get() { return v; }
    }

    public static void main(String[] args) {
        List<String> sl = new ArrayList<>();
        sl.add("a");
        List raw = sl;
        raw.add(Integer.valueOf(9));
        List<?> w = sl;
        System.out.println("wild " + w.get(0) + " " + w.get(1).getClass().getSimpleName());
        try {
            String s = (String) w.get(1);
            System.out.println("cast " + s);
        } catch (Throwable t) {
            System.out.println("cast " + t.getClass().getName());
        }
        Box<String> b = new Box<>("z");
        Box rawB = b;
        rawB.v = Integer.valueOf(2);
        try {
            System.out.println("box " + b.get());
        } catch (Throwable t) {
            System.out.println("box " + t.getClass().getName());
        }
    }
}
