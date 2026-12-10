package cases.r2_erasure_polluted;

import java.util.ArrayList;
import java.util.List;

/** F3 variations: checkcast on a polluted read into a call, a local, and a return. */
public class Main {
    static <T> T id(T x) { return x; }
    static Object idObj(Object x) { return x; }
    static <T extends Number> T num(T x) { return x; }

    static String show(Throwable t) {
        return t.getClass().getName();
    }

    public static void main(String[] args) {
        List<String> sl = new ArrayList<>();
        sl.add("ok");
        List raw = sl;
        raw.add(Integer.valueOf(123));
        try {
            String s = sl.get(1);
            System.out.println("assign " + s);
        } catch (Throwable t) {
            System.out.println("assign " + show(t));
        }
        try {
            Object o = Main.<String>id(sl.get(1));
            System.out.println("id " + o);
        } catch (Throwable t) {
            System.out.println("id " + show(t));
        }
        System.out.println("obj " + idObj(sl.get(1)));
        System.out.println("ok " + id(sl.get(0)));

        List<Integer> il = new ArrayList<>();
        il.add(4);
        List rawN = il;
        rawN.add("no");
        try {
            Number n = Main.<Integer>num(il.get(1));
            System.out.println("num " + n);
        } catch (Throwable t) {
            System.out.println("num " + show(t));
        }
        try {
            int v = il.get(1);
            System.out.println("unbox " + v);
        } catch (Throwable t) {
            System.out.println("unbox " + show(t));
        }
    }
}
