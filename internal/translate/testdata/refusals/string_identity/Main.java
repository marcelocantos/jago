package cases.string_identity;

/**
 * String == the translator refuses (🎯T47): a computed String against
 * a constant, and two computed Strings. Each diagnostic names the
 * line.
 */
public class Main {
    static boolean computedConst(String a) {
        return a == "x";
    }

    static boolean computedComputed(String a, String b) {
        return a == b;
    }

    static boolean computedNot(String a) {
        return a != "x";
    }

    public static void main(String[] args) {
        System.out.println("unused");
    }
}
