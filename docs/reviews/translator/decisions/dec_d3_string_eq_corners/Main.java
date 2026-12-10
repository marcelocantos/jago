package cases.dec_d3_string_eq_corners;

public class Main {
    static String dyn(String a, String b) { return new StringBuilder(a).append(b).toString(); }

    public static void main(String[] args) {
        String s1 = dyn("he", "llo");
        String s2 = dyn("he", "llo");

        // 1. Constant string == constant string (compile-time constant)
        System.out.println("const==: " + (("he" + "llo") == "hello"));

        // 2. CharSequence == CharSequence holding Strings!
        CharSequence cs1 = s1;
        CharSequence cs2 = s2;
        System.out.println("CharSeq==: " + (cs1 == cs2) + " !=: " + (cs1 != cs2));

        // 3. String == Object holding String!
        Object o2 = s2;
        System.out.println("Str==Obj: " + (s1 == o2) + " Obj==Str: " + (o2 == s1));

        // 4. Comparable == Comparable holding Strings!
        Comparable<?> c1 = s1;
        Comparable<?> c2 = s2;
        System.out.println("Comparable==: " + (c1 == c2));
    }
}
