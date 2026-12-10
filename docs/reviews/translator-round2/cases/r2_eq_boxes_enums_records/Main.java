package cases.r2_eq_boxes_enums_records;

/** Cache-boundary boxes, enums, and record identity (not equals). */
public class Main {
    enum Color { RED, BLUE }
    record Pair(int x, String y) {}

    public static void main(String[] args) {
        Integer a = -128, b = -128, c = -129, d = -129, e = 127, f = 127, g = 128, h = 128;
        System.out.println((a == b) + " " + (c == d) + " " + (e == f) + " " + (g == h));
        Long l1 = -128L, l2 = -128L, l3 = 128L, l4 = 128L;
        System.out.println((l1 == l2) + " " + (l3 == l4));
        Short s1 = 127, s2 = 127, s3 = 128, s4 = 128;
        System.out.println((s1 == s2) + " " + (s3 == s4));
        Character ch1 = 127, ch2 = 127, ch3 = 128, ch4 = 128;
        System.out.println((ch1 == ch2) + " " + (ch3 == ch4));
        Boolean t1 = true, t2 = Boolean.TRUE, f1 = false, f2 = Boolean.valueOf(false);
        System.out.println((t1 == t2) + " " + (f1 == f2) + " " + (t1 != f1));
        Double d1 = 1.0, d2 = 1.0;
        Float fl1 = 1.0f, fl2 = 1.0f;
        System.out.println((d1 == d2) + " " + (fl1 == fl2));
        Color c1 = Color.RED;
        System.out.println((c1 == Color.RED) + " " + (c1 != Color.BLUE) + " " + (Color.RED == Color.RED));
        Pair p1 = new Pair(1, "a"), p2 = new Pair(1, "a");
        System.out.println((p1 == p2) + " " + (p1 == p1) + " " + p1.equals(p2));
        Object op = p1;
        System.out.println((op == p1) + " " + (op != p2));
    }
}
