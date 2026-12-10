package cases.char_supplementary;

public class Main {
    public static void main(String[] args) {
        int[] cps = {
            'A', 'z', '5', ' ', '\t', '\u00A0', '\u2003',
            0x00DF, // ß
            0x03A3, // Σ
            0x1F600, // 😀
            0x10400, // DESERET CAPITAL LETTER LONG I
            0x10428, // DESERET SMALL LETTER LONG I
            0x1D7CE, // MATHEMATICAL BOLD DIGIT ZERO
            0x1D400, // MATHEMATICAL BOLD CAPITAL A
            0xD83D,  // unpaired high surrogate
            0xDE00   // unpaired low surrogate
        };
        for (int cp : cps) {
            System.out.println(Integer.toHexString(cp)
                + " letter=" + Character.isLetter(cp)
                + " digit=" + Character.isDigit(cp)
                + " ws=" + Character.isWhitespace(cp)
                + " space=" + Character.isSpaceChar(cp)
                + " upper=" + Character.isUpperCase(cp)
                + " lower=" + Character.isLowerCase(cp)
                + " toUp=" + Integer.toHexString(Character.toUpperCase(cp))
                + " toLo=" + Integer.toHexString(Character.toLowerCase(cp))
                + " cnt=" + Character.charCount(cp)
                + " dig10=" + Character.digit(cp, 10)
                + " alpha=" + Character.isAlphabetic(cp));
        }

        char[] pair = Character.toChars(0x1F600);
        System.out.println("pair: len=" + pair.length
            + " hi=" + Integer.toHexString(pair[0])
            + " lo=" + Integer.toHexString(pair[1])
            + " isHi=" + Character.isHighSurrogate(pair[0])
            + " isLo=" + Character.isLowSurrogate(pair[1])
            + " isPair=" + Character.isSurrogatePair(pair[0], pair[1])
            + " toCP=" + Integer.toHexString(Character.toCodePoint(pair[0], pair[1])));
    }
}
