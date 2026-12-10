package r4;

/** String switches. javac lowers these with hashCode and equals;
 *  this file is here to see whether a helper class appears. */
public class StringSwitch {
    static int expr(String s) {
        return switch (s) {
            case "a" -> 1;
            case "b", "c" -> 2;
            case null -> 3;
            default -> 4;
        };
    }

    static int statement(String s) {
        switch (s) {
            case "aa":
                return 1;
            case "bb":
                return 2;
            default:
                return s.length();
        }
    }

    static int many(String s) {
        return switch (s) {
            case "one" -> 1;
            case "two" -> 2;
            case "three" -> 3;
            case "four" -> 4;
            case "five" -> 5;
            case "six" -> 6;
            case "seven" -> 7;
            case "eight" -> 8;
            default -> 0;
        };
    }
}
