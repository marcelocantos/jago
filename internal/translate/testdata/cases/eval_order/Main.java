package cases.eval_order;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static final List<String> log = new ArrayList<>();

    static int v(String name, int value) {
        log.add(name);
        return value;
    }

    static boolean b(String name, boolean value) {
        log.add(name);
        return value;
    }

    static int[] arr(String name, int[] a) {
        log.add(name);
        return a;
    }

    static String flush() {
        String s = String.join(",", log);
        log.clear();
        return s;
    }

    static int three(int a, int b, int c) {
        return a * 100 + b * 10 + c;
    }

    int field;

    Main self(String name) {
        log.add(name);
        return this;
    }

    public static void main(String[] args) {
        int r = v("a", 1) + v("b", 2) * v("c", 3) - v("d", 4);
        System.out.println(r + " " + flush());
        boolean x = b("p", false) && b("q", true) || b("r", true) && b("s", false) || b("t", true);
        System.out.println(x + " " + flush());
        boolean y = b("p", true) | b("q", true) & b("r", false) ^ b("s", true);
        System.out.println(y + " " + flush());
        int t = b("cond", true) ? v("then", 1) : v("else", 2);
        int u = b("c1", false) ? v("a", 1) : b("c2", false) ? v("b", 2) : v("c", 3);
        System.out.println(t + " " + u + " " + flush());
        System.out.println(three(v("x", 1), v("y", 2), v("z", 3)) + " " + flush());
        int i = 5;
        int j = i++ + i++ * ++i - i-- + --i;
        int k = i;
        k += k++ + ++k;
        int m = 3;
        m = m++ + m;
        int n = 3;
        n = n++;
        int p = 2;
        p += p *= p += 1;
        System.out.println(i + " " + j + " " + k + " " + m + " " + n + " " + p);
        int[] a = {10, 20, 30, 40};
        int idx = 0;
        a[idx++] = a[idx++] + a[idx];
        int w = 1;
        a[w] = w = 3;
        int[] bb = {0, 0, 0, 0};
        int q = 0;
        bb[q++] += q++ * 10;
        bb[q] = bb[q++] + q;
        System.out.println(a[0] + " " + a[1] + " " + a[2] + " " + a[3] + " " + idx + " " + w + " " + bb[0] + bb[1] + bb[2] + bb[3] + " " + q);
        int[] data = {1, 2, 3};
        arr("array", data)[v("index", 1)] = v("value", 99);
        arr("array2", data)[v("index2", 0)] += v("rhs", 5);
        System.out.println(data[0] + " " + data[1] + " " + flush());
        try {
            int[] none = null;
            arr("null array", none)[v("idx", 0)] = v("rhs", 1);
        } catch (NullPointerException e) {
            System.out.println("npe after " + flush());
        }
        try {
            arr("short", data)[v("idx", 9)] = v("rhs", 1);
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println("aioobe after " + flush());
        }
        try {
            int z = v("left", 1) / v("zero", 0) + v("never", 1);
            System.out.println(z);
        } catch (ArithmeticException e) {
            System.out.println("ae after " + flush());
        }
        Main obj = new Main();
        obj.self("recv").field = v("fieldval", 7);
        obj.self("recv2").field += v("add", 3);
        Main none = null;
        try {
            none.field = v("evaluated first", 1);
        } catch (NullPointerException e) {
            System.out.println("field npe after " + flush());
        }
        try {
            none.self(String.valueOf(v("arg", 1)));
        } catch (NullPointerException e) {
            System.out.println("call npe after " + flush() + " " + obj.field);
        }
        String s = "a" + v("s1", 1) + v("s2", 2) + (v("s3", 3) + v("s4", 4)) + 'c' + 1 + 2;
        String s2 = 1 + 2 + "x" + 1 + 2 + 'c' + 'd' + ('c' + 'd');
        StringBuilder sb = new StringBuilder();
        sb.append(v("first", 1)).append(v("second", 2)).insert(0, v("third", 3));
        System.out.println(s + " " + s2 + " " + sb + " " + flush());
        long big = Integer.MAX_VALUE + 1 + 1L;
        long big2 = 1L + Integer.MAX_VALUE + 1;
        double dd = 1 / 2 + 3 / 2.0 + 5 / 2;
        System.out.println(big + " " + big2 + " " + dd + " " + (1 + 2 + "3" + 4 + 5) + " " + (char) ('a' + 1) + ('a' + 1) + " " + (5 > 3 == true) + " " + (1 < 2 == 2 > 1) + " " + (-2 * -3 + -4 % 3) + " " + (!false ^ true & false));
    }
}
