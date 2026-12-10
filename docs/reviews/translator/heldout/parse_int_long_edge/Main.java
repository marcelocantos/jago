package cases.parse_int_long_edge;

public class Main {
    static void tryInt(String s, int radix) {
        try {
            int v = radix == -1 ? Integer.parseInt(s) : Integer.parseInt(s, radix);
            System.out.println("int(" + s + "," + radix + ")=" + v);
        } catch (Throwable t) {
            System.out.println("int(" + s + "," + radix + ") THREW " + t.getClass().getSimpleName() + ": " + t.getMessage());
        }
    }

    static void tryLong(String s, int radix) {
        try {
            long v = radix == -1 ? Long.parseLong(s) : Long.parseLong(s, radix);
            System.out.println("long(" + s + "," + radix + ")=" + v);
        } catch (Throwable t) {
            System.out.println("long(" + s + "," + radix + ") THREW " + t.getClass().getSimpleName() + ": " + t.getMessage());
        }
    }

    public static void main(String[] args) {
        String[] intInputs = {
            null, "", "+", "-", "+0", "-0", "+42", "-42", "007",
            "-2147483648", "2147483647", "2147483648", "-2147483649",
            " 1", "1 ", "1_000", "abc", "99999999999999999999"
        };
        for (String s : intInputs) {
            tryInt(s, -1);
        }
        tryInt("1010", 2);
        tryInt("-7fffffff", 16);
        tryInt("-80000000", 16);
        tryInt("80000000", 16);
        tryInt("z", 36);
        tryInt("10", 1);
        tryInt("10", 37);

        String[] longInputs = {
            null, "", "+", "-", "+0", "-0", "+42", "007",
            "-9223372036854775808", "9223372036854775807",
            "9223372036854775808", "-9223372036854775809",
            " 1", "1L"
        };
        for (String s : longInputs) {
            tryLong(s, -1);
        }
        tryLong("-8000000000000000", 16);
        tryLong("8000000000000000", 16);
        tryLong("zz", 36);
        tryLong("10", 1);
        tryLong("10", 37);
    }
}
