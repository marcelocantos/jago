package cases.str_identity_hidden;

public class Main {
    static String build(String a, String b) {
        return new StringBuilder(a).append(b).toString();
    }

    static boolean sameObj(Object a, Object b) {
        return a == b;
    }

    static boolean diffObj(Object a, Object b) {
        return a != b;
    }

    public static void main(String[] args) {
        String lit1 = "hello";
        String dyn1 = build("hel", "lo");
        String dyn2 = build("hel", "lo");

        // Through Object variables, Java compares references:
        // dyn1 and dyn2 are distinct String instances, so sameObj MUST be false!
        System.out.println("sameObj(lit, dyn1): " + sameObj(lit1, dyn1));
        System.out.println("sameObj(dyn1, dyn2): " + sameObj(dyn1, dyn2));
        System.out.println("diffObj(dyn1, dyn2): " + diffObj(dyn1, dyn2));
        System.out.println("sameObj(dyn1, dyn1): " + sameObj(dyn1, dyn1));
        System.out.println("sameObj(null, null): " + sameObj(null, null));
        System.out.println("sameObj(lit, null): " + sameObj(lit1, null));

        // Null checks on String
        String ns = null;
        System.out.println("null checks: " + (ns == null) + " " + (ns != null) + " " + (lit1 == null) + " " + (lit1 != null));

        // Ternary with Object static type holding String
        Object t1 = true ? dyn1 : Integer.valueOf(1);
        Object t2 = true ? dyn2 : Integer.valueOf(2);
        System.out.println("ternary obj ==: " + (t1 == t2));

        // Switch on String
        for (String s : new String[]{dyn1, "world", "other"}) {
            switch (s) {
                case "hello" -> System.out.println("sw: hello");
                case "world" -> System.out.println("sw: world");
                default -> System.out.println("sw: default " + s);
            }
        }
    }
}
