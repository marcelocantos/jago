package cases.switch_classic;

public class Main {
    enum Color {
        RED, GREEN, BLUE
    }

    static String classic(int n) {
        StringBuilder sb = new StringBuilder();
        switch (n) {
            case 1:
                sb.append("one ");
            case 2:
                sb.append("two ");
                break;
            default:
                sb.append("default ");
            case 3:
                sb.append("three ");
            case 4: {
                sb.append("four ");
                break;
            }
            case 5:
            case 6:
                sb.append("five-six ");
        }
        return sb.toString().trim();
    }

    static int days(int month, boolean leap) {
        switch (month) {
            case 4, 6, 9, 11:
                return 30;
            case 2:
                return leap ? 29 : 28;
            default:
                if (month < 1 || month > 12) {
                    throw new IllegalArgumentException("month " + month);
                }
                return 31;
        }
    }

    static String grade(char c) {
        switch (Character.toUpperCase(c)) {
            case 'A':
                return "excellent";
            case 'B':
            case 'C':
                return "good";
            case 'D':
                return "pass";
            case 'F':
                return "fail";
        }
        return "unknown";
    }

    static String onString(String s) {
        switch (s) {
            case "":
                return "empty";
            case "a":
            case "A":
                return "letter a";
            case "Aa":
                return "Aa";
            case "BB":
                return "BB (same hash as Aa)";
            case "null":
                return "the word null";
            default:
                return "other:" + s.length();
        }
    }

    static int onEnum(Color c) {
        int score = 0;
        switch (c) {
            case RED:
                score += 1;
            case GREEN:
                score += 10;
                break;
            case BLUE:
                score += 100;
        }
        return score;
    }

    static String modern(Object o) {
        return switch (o) {
            case null -> "null";
            case Integer i when i < 0 -> "negative int";
            case Integer i -> "int " + i;
            case Long l -> "long " + l;
            case String s when s.isEmpty() -> "empty string";
            case String s -> "string " + s.length();
            case Color c -> "color " + c.ordinal();
            case int[] arr -> "ints " + arr.length;
            case Object[] arr -> "objects " + arr.length;
            default -> o.getClass().getSimpleName();
        };
    }

    static int yielding(String op, int a, int b) {
        return switch (op) {
            case "+" -> a + b;
            case "-" -> a - b;
            case "max" -> {
                if (a > b) {
                    yield a;
                }
                yield b;
            }
            case "sum-to" -> {
                int t = 0;
                for (int i = a; i <= b; i++) {
                    t += i;
                }
                yield t;
            }
            default -> throw new UnsupportedOperationException(op);
        };
    }

    static String nested(int a, String b) {
        switch (a) {
            case 0:
                switch (b) {
                    case "x":
                        return "0x";
                    case "y":
                        break;
                    default:
                        return "0?";
                }
                return "0y-after";
            case 1:
                for (int i = 0; i < 3; i++) {
                    switch (i) {
                        case 1:
                            continue;
                        case 2:
                            return "1:" + i;
                    }
                }
                return "1:none";
            default:
                return "?";
        }
    }

    public static void main(String[] args) {
        StringBuilder sb = new StringBuilder();
        for (int n = 0; n <= 7; n++) {
            sb.append(n).append('=').append(classic(n)).append("; ");
        }
        System.out.println(sb);
        System.out.println(days(2, true) + " " + days(2, false) + " " + days(4, false) + " " + days(12, false) + " " + grade('a') + " " + grade('c') + " " + grade('F') + " " + grade('z') + " " + onString("") + "|" + onString("A") + "|" + onString("Aa") + "|" + onString("BB") + "|" + onString("null") + "|" + onString("zzz") + " " + onEnum(Color.RED) + " " + onEnum(Color.GREEN) + " " + onEnum(Color.BLUE));
        try {
            days(13, false);
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        try {
            onString(null);
        } catch (NullPointerException e) {
            System.out.println("switch on null string");
        }
        try {
            onEnum(null);
        } catch (NullPointerException e) {
            System.out.println("switch on null enum");
        }
        Object[] samples = {null, -5, 5, 5L, "", "abc", Color.BLUE, new int[2], new String[3], 1.5, 'c'};
        StringBuilder m = new StringBuilder();
        for (Object o : samples) {
            m.append(modern(o)).append(", ");
        }
        System.out.println(m);
        System.out.println(yielding("+", 2, 3) + " " + yielding("-", 2, 3) + " " + yielding("max", 2, 3) + " " + yielding("sum-to", 1, 100) + " " + nested(0, "x") + " " + nested(0, "y") + " " + nested(0, "z") + " " + nested(1, "") + " " + nested(2, ""));
        try {
            yielding("%", 1, 2);
        } catch (UnsupportedOperationException e) {
            System.out.println(e.getMessage());
        }
        long big = 3;
        int key = (int) big;
        final int LIMIT = 3;
        String r;
        switch (key) {
            case LIMIT -> r = "limit";
            case LIMIT + 1 -> r = "limit+1";
            case Integer.MAX_VALUE -> r = "max";
            case 'a' -> r = "char a";
            default -> r = "none";
        }
        byte bt = 2;
        String rb = switch (bt) {
            case 1 -> "b1";
            case 2 -> "b2";
            default -> "b?";
        };
        Integer boxed = 97;
        String rc = switch (boxed) {
            case 97 -> "ninety-seven";
            default -> "other";
        };
        System.out.println(r + " " + rb + " " + rc);
    }
}
