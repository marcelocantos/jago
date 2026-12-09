package cases.string_switch;

public class Main {
    static int classify(String s) {
        switch (s) {
            case "one":
                return 1;
            case "two":
            case "deux":
                return 2;
            case "three":
                System.out.println("falling");
            case "four":
                return 4;
            default:
                return -1;
        }
    }

    static String day(int d) {
        String name;
        switch (d) {
            case 1: name = "Mon"; break;
            case 2: name = "Tue"; break;
            case 6:
            case 7: name = "Weekend"; break;
            default: name = "Other";
        }
        return name;
    }

    static String charKind(char c) {
        switch (c) {
            case 'a': case 'e': case 'i': case 'o': case 'u':
                return "vowel";
            case ' ':
                return "space";
            default:
                return Character.isDigit(c) ? "digit" : "other";
        }
    }

    public static void main(String[] args) {
        for (String s : new String[] {"one", "two", "deux", "three", "four", "five", ""}) {
            System.out.println(s + " -> " + classify(s));
        }
        for (int d = 0; d <= 7; d++) {
            System.out.print(day(d) + " ");
        }
        System.out.println();
        for (char c : "a 1z".toCharArray()) {
            System.out.println(charKind(c));
        }
        int n = 3;
        int total = 0;
        switch (n) {
            default:
                total += 100;
            case 1:
                total += 1;
            case 2:
                total += 2;
                break;
            case 4:
                total += 4;
        }
        System.out.println(total);
        Integer boxed = 2;
        switch (boxed) {
            case 2 -> System.out.println("boxed two");
            default -> System.out.println("boxed other");
        }
        String kind = switch (n) {
            case 1, 2 -> "small";
            case 3 -> {
                String t = "med";
                yield t + "ium";
            }
            default -> "large";
        };
        System.out.println(kind);
        int len = switch ("abc") {
            case "abc": yield 3;
            default: yield 0;
        };
        System.out.println(len);
        outer:
        for (int i = 0; i < 3; i++) {
            switch (i) {
                case 0:
                    continue outer;
                case 1:
                    System.out.println("one");
                    break;
                default:
                    System.out.println("breaking out");
                    break outer;
            }
            System.out.println("after switch " + i);
        }
        try {
            String nothing = null;
            switch (nothing) {
                case "x": System.out.println("x"); break;
                default: System.out.println("default");
            }
        } catch (NullPointerException e) {
            System.out.println("NPE on null switch");
        }
    }
}
