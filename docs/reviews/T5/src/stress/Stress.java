package stress;

import static java.lang.Math.PI;
import static java.lang.Math.max;

import java.io.IOException;
import java.io.Serializable;
import java.io.StringWriter;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.function.Function;
import java.util.function.IntFunction;
import java.util.function.Supplier;

public class Stress implements Api {
    int fieldX = Integer.parseInt("1");

    static <T> T id(T t) {
        return t;
    }

    static <T extends Comparable<T>> T bigger(T a, T b) {
        return a.compareTo(b) >= 0 ? a : b;
    }

    static <T> void addBack(List<T> a, T v) {
        a.set(0, v);
    }

    static String pick(String s) {
        return s;
    }

    static String pick(Object o) {
        return "o";
    }

    static String pick(int i) {
        return "i";
    }

    static void va(String fmt, Object... args) {}

    static void pickv(String s) {}

    static void pickv(Object... xs) {}

    void inference() {
        String s = id("hi");
        Integer n = id(1);
        List<String> one = List.of("a");
        String big = bigger("a", "b");
        ArrayList<String> diamond = new ArrayList<>();
        List<String> raw = new ArrayList<String>();
        Object unused = s + n + one + big + diamond + raw;
    }

    void wild(List<? extends Number> in, List<? super Integer> out) {
        Number n = in.get(0);
        out.add(1);
        Object cap = in.get(0);
        addBack(out, 1);
        Object unused = n + ":" + cap;
    }

    <T extends Runnable & Serializable> void both(T t) {
        t.run();
    }

    void intersect() {
        Object o = (Runnable & Serializable) () -> {};
        both((Runnable & Serializable) o);
    }

    void lambdas() {
        Function<String, Integer> f = s -> s.length();
        Comparator<String> c = (a, b) -> a.compareTo(b);
        Comparator<String> v = (var a, var b) -> a.compareTo(b);
        Supplier<String> sup = () -> "x";
        int n = f.apply("ab");
        int m = c.compare("a", "b");
        int k = v.compare("a", "b");
        String s = sup.get();
        Object unused = n + m + k + s;
    }

    void refs(List<String> xs) {
        Function<String, Integer> unbound = String::length;
        Supplier<Object> ctor = Object::new;
        java.util.function.IntBinaryOperator stat = Math::max;
        Supplier<String> bound = this::toString;
        IntFunction<int[]> array = int[]::new;
        int n = unbound.apply("ab");
        Object o = ctor.get();
        int m = stat.applyAsInt(1, 2);
        String s = bound.get();
        int[] a = array.apply(3);
        Object unused = n + o.toString() + m + s + a.length + xs.size();
    }

    void anon() {
        int n = 3;
        Object o = new Object() {
            int f = 1;

            @Override
            public String toString() {
                return "anon" + f + n + fieldX;
            }
        };
        String s = o.toString();
        Object unused = s;
    }

    void local(String cap) {
        final int n = 5;
        class Local {
            Local(int x) {
                this.x = x;
            }

            int x;

            String hi() {
                return cap + n + x;
            }
        }
        String s = new Local(4).hi();
        Object unused = s;
    }

    class Inner {
        final int v;

        Inner(int v) {
            this.v = v;
        }

        Inner(int v, int w) {
            this.v = v + w;
        }

        class Deeper {
            int z;

            Deeper() {}

            Deeper(int z) {
                this.z = z;
            }
        }
    }

    void makeInner() {
        Inner a = new Inner(1);
        Inner b = new Inner(1, 2);
        Inner.Deeper d0 = a.new Deeper();
        Inner.Deeper d1 = a.new Deeper(3);
        Object unused = a.v + b.v + d0.z + d1.z;
    }

    void vars() {
        var list = List.of(1, 2, 3);
        int sum = 0;
        for (var n : list) {
            sum += n;
        }
        Object unused = sum;
    }

    void varargs() {
        va("n=%d", 1, "x");
        pickv("a");
        pickv("a", "b");
    }

    void staticImports() {
        int m = max(1, 2);
        double wide = max(1.0, 2.0);
        double p = PI;
        Object unused = m + wide + p;
    }

    void overloads() {
        String a = pick("a");
        String b = pick(1);
        String c = pick((Object) "a");
        Object unused = a + b + c;
    }

    static class Base {
        String m(String s) {
            return s;
        }

        void m(int i) {}
    }

    static class Child extends Base {
        @Override
        String m(String s) {
            return super.m(s);
        }

        void run() {
            String s = m("x");
            m(1);
            String t = super.m("y");
            Object unused = s + t;
        }
    }

    void callsChild() {
        new Child().run();
        String s = new Base().m("z");
        Object unused = s;
    }

    void shadow(String x) {
        String seen = x;
        class Box {
            String x = "inner";

            String both(String x) {
                return x + this.x + fieldX;
            }
        }
        String out = new Box().both("p");
        Object unused = seen + out;
    }

    void resources() throws IOException {
        try (StringWriter w = new StringWriter()) {
            w.write("z");
        }
    }

    void multiCatch() {
        try {
            Class.forName("no.such.Class");
        } catch (ClassNotFoundException | IllegalStateException e) {
            String m = e.getMessage();
            Object unused = m;
        }
    }

    void labelled() {
        outer:
        for (int i = 0; i < 2; i++) {
            for (int j = 0; j < 2; j++) {
                if (j == 1) {
                    break outer;
                }
            }
        }
    }

    void iface() {
        int a = dflt();
        int b = Api.stat();
        Object unused = a + b;
    }

    @Marks(
            value = "z\"",
            n = -1,
            big = -9223372036854775808L,
            d = -0.0,
            f = -1.5f,
            c = '\'',
            b = true,
            y = 3,
            h = 4,
            type = String.class,
            e = Kind.B,
            names = {"a", "b\"c"},
            nested = @InnerAnn(v = 9))
    List<@Marks("t") String> marked(Stress this, int x) {
        String @Marks("a") [] arr = new String @Marks("b") [1];
        int @Marks("o") [] @Marks("i") [] dims = new int @Marks("o2") [1] @Marks("i2") [2];
        return List.of(arr[0] + dims.length + x);
    }

    static {
        int n = Integer.parseInt("2");
        if (n < 0) {
            throw new IllegalStateException("no");
        }
    }
}
