package cases.str_modern_concat;

import java.util.stream.Collectors;

public class Main {
    static class NullStr {
        @Override public String toString() { return null; }
    }

    public static void main(String[] args) {
        // Text block with escapes: \s, line continuation \, triple quotes
        String tb = """
                line1\s\s
                line2 \
                continued
                "quoted" \"""
                """;
        System.out.println("tb len=" + tb.length() + " repr=[" + tb.replace("\n", "\\n") + "]");

        // repeat
        System.out.println("rep0=[" + "ab".repeat(0) + "] rep3=[" + "ab".repeat(3) + "]");
        try {
            "a".repeat(-1);
        } catch (IllegalArgumentException e) {
            System.out.println("rep-1: " + e.getClass().getSimpleName());
        }

        // strip vs trim on ASCII control vs Unicode whitespace
        String ws = "\u0000 \t\u00A0\u2000\u3000abc\u3000\u2000\u00A0\u001F";
        System.out.println("trim len=" + ws.trim().length());
        System.out.println("strip len=" + ws.strip().length());
        System.out.println("stripLead len=" + ws.stripLeading().length());
        System.out.println("stripTrail len=" + ws.stripTrailing().length());
        System.out.println("blank: nbsp=" + "\u00A0".isBlank() + " em=" + "\u2000".isBlank() + " ideo=" + "\u3000".isBlank() + " nul=" + "\u0000".isBlank() + " empty=" + "".isBlank());

        // chars() and codePoints() streams
        String s = "A\uD83D\uDE00B";
        System.out.println("chars=" + s.chars().mapToObj(Integer::toHexString).collect(Collectors.joining(",")));
        System.out.println("cps=" + s.codePoints().mapToObj(Integer::toHexString).collect(Collectors.joining(",")));

        // Concatenation of null, char, primitives, boxed, null-returning toString in every order
        String nstr = null;
        Object nobj = null;
        char ch = 'X';
        Integer bi = 42;
        Integer bnull = null;
        System.out.println("c1: " + (nstr + ch + 1 + 2));
        System.out.println("c2: " + (1 + 2 + ch + "" + nobj));
        System.out.println("c3: " + ("" + bi + "|" + bnull + "|" + new NullStr() + "|" + true + "|" + (byte) 5 + "|" + (short) -3 + "|" + 9L + "|" + 1.5f + "|" + -0.0));
        System.out.println("c4: " + (nstr + nstr));
    }
}
