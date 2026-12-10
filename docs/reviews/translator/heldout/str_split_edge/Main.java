package cases.str_split_edge;

import java.util.Arrays;

public class Main {
    static void show(String s, String regex, int limit) {
        String[] r = limit == Integer.MIN_VALUE ? s.split(regex) : s.split(regex, limit);
        System.out.println("split(" + quote(s) + ", " + quote(regex) + ", " + (limit == Integer.MIN_VALUE ? "def" : limit) + ") -> len=" + r.length + " " + Arrays.toString(r));
    }

    static String quote(String s) { return "\"" + s + "\""; }

    public static void main(String[] args) {
        int[] limits = {Integer.MIN_VALUE, -1, 0, 1, 2, 5};
        for (int lim : limits) {
            show("a,,b,,,", ",", lim);
            show(",a,", ",", lim);
            show("", ",", lim);
            show("", "", lim);
            show("abc", "", lim);
            show("a.b.c", ".", lim);
            show("a.b.c", "\\.", lim);
            show("a|b|c", "|", lim);
            show("a|b|c", "\\|", lim);
            show("a$b$c", "\\$", lim);
            show("123abc456def", "[a-z]+", lim);
            show("hello", "xyz", lim);
            show(",,,", ",", lim);
        }
    }
}
