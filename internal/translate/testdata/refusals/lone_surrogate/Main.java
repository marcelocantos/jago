package cases.lone_surrogate;

// Round 3, service_literal: the front end decodes string constants with
// encoding/json, which turns a lone surrogate into U+FFFD. A string
// constant holding U+FFFD cannot be told from one that held a lone
// surrogate, so each use is refused (D76).
public class Main {
    static final String HIGH = "a\ud800b";
    static final String FOLDED = HIGH + "c";

    static int literal() {
        String s = "a\ud800b";
        return s.charAt(1);
    }

    static int field() {
        return HIGH.charAt(1) + FOLDED.length();
    }

    static String label(String s) {
        switch (s) {
            case "\udfff":
                return "low";
            default:
                return "other";
        }
    }

    static int replacement() {
        return "�".length();
    }

    static int fine() {
        return "a😀b".length();
    }

    public static void main(String[] args) {
        System.out.println(literal() + field() + label("x") + replacement() + fine());
    }
}
