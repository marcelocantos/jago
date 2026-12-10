package cases.r2_pattern_refuse;

/** Record deconstruction is a diagnosed pattern, not a guessed translation. */
public class Main {
    record Rec(int x) {}

    public static void main(String[] args) {
        Object o = new Rec(4);
        String s = switch (o) {
            case Rec(int x) -> "d" + x;
            default -> "no";
        };
        System.out.println(s);
    }
}
