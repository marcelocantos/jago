package r2;

/** Constant labels, a multi-label, a null label, a pattern and a guard. */
public class Cases {
    static int classic(int n) {
        switch (n) {
            case 1:
                return 10;
            case 2:
                return 20;
            default:
                return 0;
        }
    }

    static int multi(int n) {
        return switch (n) {
            case 1, 2 -> 10;
            case 3 -> 30;
            default -> 0;
        };
    }

    static String rules(Object o) {
        return switch (o) {
            case null -> "null";
            case String s when s.length() > 1 -> s;
            case String s -> s;
            case Integer i -> Integer.toString(i);
            default -> "?";
        };
    }
}
