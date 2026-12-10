package cases.string_concat;

public class Main {
    static final String CONST = "c" + 1 + 'x' + 2.0 + true + null;
    static final int N = 3;
    static final String FOLDED = "n=" + N * 2 + (N > 2 ? "big" : "small");

    static String describe(Object o) {
        return "<" + o + ">";
    }

    public static void main(String[] args) {
        String s = null;
        Object o = null;
        Integer boxed = null;
        char c = 'q';
        char[] chars = {'a', 'b'};
        int[] ints = {1};
        StringBuilder sb = new StringBuilder("sb");
        System.out.println(CONST + " " + FOLDED + " " + s + o + boxed + " " + (s + s) + " " + ("" + c + c) + " " + (c + c) + " " + (c + "" + c) + " " + (1 + 2 + "3") + ("1" + 2 + 3) + (1 + (2 + "3")) + " " + ('a' + 'b' + "c") + ("c" + 'a' + 'b') + " " + (1.0f + "f") + (1.0 + "d") + (1e10 + "") + (100.0f + "") + (1L + "L") + ((byte) 1 + "b") + ((short) 2 + "s") + " " + (true + "" + false) + " " + sb + describe(sb) + " " + describe(null) + describe(1) + describe('x') + describe(2.5f));
        String acc = "";
        for (int i = 0; i < 5; i++) {
            acc += i;
            acc += ',';
            acc += i % 2 == 0;
        }
        String t = "x";
        t += 1 + 2;
        t += 'c' + 1;
        t += (char) ('c' + 1);
        t += null;
        t += 1.5;
        t += new int[0].length;
        String u = null;
        u += "tail";
        u += null;
        String v = "a";
        v = v + v + v;
        v += v;
        System.out.println(acc + " " + t + " " + u + " " + v + " " + v.length() + " " + String.valueOf(chars) + " " + ("" + chars.length) + " " + ("x" + ints.length + ints[0]));
        String multi = "line1\n" + "line2\t" + "tab" + '\n' + "quote\"" + '\'' + "\\" + "é" + "\0".length();
        long big = Long.MIN_VALUE;
        double tiny = Double.MIN_VALUE;
        float nan = Float.NaN;
        System.out.println(multi.replace("\n", "|").replace("\t", ">") + " " + big + "" + tiny + nan + -0.0 + 0.0f + Integer.MIN_VALUE + (char) 65 + (int) 'A' + 07 + 0x1F + 0b101 + 1_000 + 1e3 + 1e-3 + 100L + 1.0f + 'a');
        StringBuilder b = new StringBuilder();
        b.append("x").append(1).append('c').append(2L).append(1.5f).append(2.5).append(true).append((Object) null).append((String) null).append(chars).append(sb).append(new StringBuilder("in")).append(c + 1).append((char) (c + 1)).append(ints.length);
        String joined = String.join("/", "a", s, "c") + String.valueOf((Object) s) + s + String.valueOf(o).length();
        System.out.println(b + " " + joined + " " + "abc".concat("def") + "x".concat("") + " " + ("a" + "b" == "ab" ? "same" : "different").length() + " " + ("null" + null).equals("nullnull") + " " + (s + "x").length() + " " + ("" + null + null).length());
        try {
            String npe = s.concat("x");
            System.out.println(npe);
        } catch (NullPointerException e) {
            System.out.println("concat on null");
        }
        try {
            System.out.println("x".concat(s));
        } catch (NullPointerException e) {
            System.out.println("concat of null");
        }
    }
}
