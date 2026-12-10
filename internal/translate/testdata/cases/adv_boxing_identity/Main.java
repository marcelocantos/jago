package cases.adv_boxing_identity;

// Boxing caches and identity: Integer.valueOf caches -128..127, Long and
// Short and Byte and Character theirs; == on boxes compares references;
// unboxing null throws; mixed arithmetic unboxes and widens.
public class Main {
    public static void main(String[] args) {
        Integer a = 127, b = 127, c = 128, d = 128;
        System.out.println((a == b) + " " + (c == d) + " " + c.equals(d));
        Long l1 = 127L, l2 = 127L, l3 = 128L, l4 = 128L;
        System.out.println((l1 == l2) + " " + (l3 == l4));
        Character ch1 = 'a', ch2 = 'a', ch3 = 'Ā', ch4 = 'Ā';
        System.out.println((ch1 == ch2) + " " + (ch3 == ch4));
        Boolean t1 = true, t2 = Boolean.valueOf("TRUE");
        System.out.println(t1 == t2);
        Integer n = null;
        try { int x = n; } catch (NullPointerException e) { System.out.println("NPE unbox"); }
        Integer i = 5;
        long w = i + 3L;
        double dd = i / 2;
        System.out.println(w + " " + dd + " " + (i == 5) + " " + (i.equals(5L)));
        Object o = true ? 1 : "s";
        Object p = true ? 1 : 2.0;
        System.out.println(o + " " + p);
        Integer x = null;
        try { Object q = true ? x : 0; System.out.println(q); } catch (NullPointerException e) { System.out.println("NPE ternary"); }
        System.out.println(Integer.valueOf(-129) == Integer.valueOf(-129));
    }
}
