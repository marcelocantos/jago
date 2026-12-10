package r3;

/** String switch, statement switch, and an enum switch. */
public class Switchy {
    static int onString(String s) {
        return switch (s) {
            case "a" -> tick("sa");
            case "b", "c" -> tick("sbc");
            case null -> tick("snull");
            default -> tick("sdef");
        };
    }

    static int statement(String s) {
        switch (s) {
            case "a":
                return tick("ta");
            case "b":
            case "c":
                return tick("tbc");
            default:
                return tick("tdef");
        }
    }

    static int onEnum(Kind k) {
        return switch (k) {
            case A -> tick("ea");
            case B -> tick("eb");
            case C -> tick("ec");
        };
    }

    static int tick(String s) {
        return s.length();
    }
}
