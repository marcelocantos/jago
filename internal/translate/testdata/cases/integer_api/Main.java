package cases.integer_api;

public class Main {
    static void parse(String s) {
        try {
            System.out.print(Integer.parseInt(s) + " ");
        } catch (NumberFormatException e) {
            System.out.print("[" + e.getMessage() + "] ");
        }
    }

    static void parseLong(String s, int radix) {
        try {
            System.out.print(Long.parseLong(s, radix) + " ");
        } catch (NumberFormatException e) {
            System.out.print("[" + e.getMessage() + "] ");
        }
    }

    static void parseDouble(String s) {
        try {
            System.out.print(Double.parseDouble(s) + " ");
        } catch (NumberFormatException e) {
            System.out.print("[" + e.getMessage() + "] ");
        } catch (NullPointerException e) {
            System.out.print("[npe] ");
        }
    }

    public static void main(String[] args) {
        for (String s : new String[] {"42", "-0", "+7", "2147483647", "2147483648", "-2147483648", "-2147483649", "", " 1", "1 ", "1_000", "0x10", "12a", "--1", "+", "٣", null}) {
            parse(s);
        }
        System.out.println();
        parseLong("zz", 36);
        parseLong("-80000000", 16);
        parseLong("9223372036854775808", 10);
        parseLong("11", 1);
        parseLong("11", 37);
        parseLong("102", 2);
        parseLong("", 10);
        System.out.println();
        for (String s : new String[] {"1.5", "1e3", ".5", "5.", "0x1.8p1", "NaN", "Infinity", "-Infinity", "1.5f", "1.5d", " 2 ", "1,5", "", "abc", "1e", "+.1e-2", null}) {
            parseDouble(s);
        }
        System.out.println();
        int v = 0b1011_0000;
        System.out.println(Integer.toString(255, 16) + " " + Integer.toString(-255, 2) + " " + Integer.toString(35, 36) + " " + Integer.toString(5, 99) + " " + Integer.toHexString(-1) + " " + Integer.toOctalString(8) + " " + Integer.toBinaryString(v) + " " + Integer.toUnsignedString(-1) + " " + Integer.parseUnsignedInt("4294967295") + " " + Integer.toUnsignedLong(-1) + " " + Integer.valueOf("77") + " " + Integer.decode("0x1F") + " " + Integer.decode("-010") + " " + Integer.decode("#ff"));
        System.out.println(Integer.highestOneBit(v) + " " + Integer.lowestOneBit(v) + " " + Integer.numberOfLeadingZeros(v) + " " + Integer.numberOfTrailingZeros(v) + " " + Integer.bitCount(v) + " " + Integer.reverse(v) + " " + Integer.reverseBytes(v) + " " + Integer.rotateLeft(v, 28) + " " + Integer.rotateRight(v, 4) + " " + Integer.signum(-v) + " " + Integer.compare(3, 7) + " " + Integer.compareUnsigned(-1, 1) + " " + Integer.divideUnsigned(-1, 2) + " " + Integer.remainderUnsigned(-1, 7) + " " + Integer.max(3, 7) + " " + Integer.min(3, 7) + " " + Integer.sum(3, 7) + " " + Integer.hashCode(99) + " " + Integer.MAX_VALUE + Integer.MIN_VALUE + " " + Integer.SIZE + Integer.BYTES);
        long lv = 0xF0F0_F0F0_F0F0L;
        System.out.println(Long.toString(lv, 32) + " " + Long.toHexString(lv) + " " + Long.toBinaryString(5L) + " " + Long.toOctalString(-1L) + " " + Long.highestOneBit(lv) + " " + Long.numberOfLeadingZeros(lv) + " " + Long.numberOfTrailingZeros(lv) + " " + Long.bitCount(lv) + " " + Long.reverse(lv) + " " + Long.rotateLeft(lv, 8) + " " + Long.compareUnsigned(-1L, 1L) + " " + Long.divideUnsigned(-1L, 3L) + " " + Long.remainderUnsigned(-1L, 10L) + " " + Long.toUnsignedString(-1L) + " " + Long.parseUnsignedLong("18446744073709551615") + " " + Long.decode("-0x10") + " " + Long.MAX_VALUE + " " + Long.MIN_VALUE + " " + Long.valueOf(12).intValue());
        System.out.println(Short.parseShort("-32768") + " " + Byte.parseByte("7f", 16) + " " + Short.MAX_VALUE + Short.MIN_VALUE + " " + Byte.MAX_VALUE + Byte.MIN_VALUE + " " + Short.toUnsignedInt((short) -1) + " " + Byte.toUnsignedInt((byte) -1) + " " + Short.compare((short) 1, (short) 2) + " " + Short.valueOf((short) 5).hashCode() + " " + Byte.valueOf((byte) -5).hashCode() + " " + (Short.reverseBytes((short) 0x1234) == 0x3412));
        try {
            Byte.parseByte("128");
        } catch (NumberFormatException e) {
            System.out.println(e.getMessage());
        }
        try {
            Short.parseShort("40000");
        } catch (NumberFormatException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(Double.toString(100) + " " + Double.valueOf("1e-5") + " " + Double.MAX_VALUE + " " + Double.MIN_VALUE + " " + Double.MIN_NORMAL + " " + Double.isInfinite(1 / 0.0) + " " + Double.isFinite(Double.NaN) + " " + Double.compare(1.0, 2.0) + " " + Double.max(1, 2) + " " + Double.sum(0.1, 0.2) + " " + Double.toHexString(1.0) + " " + Double.toHexString(-0.5) + " " + (int) Double.doubleToLongBits(2.0) + " " + Float.MAX_VALUE + " " + Float.MIN_VALUE + " " + Float.toString(1e10f) + " " + Float.compare(0f, -0f) + " " + Float.intBitsToFloat(0x40490fdb) + " " + Float.isNaN(0f / 0f) + " " + Float.valueOf("3.4028235e38") + " " + Float.parseFloat("1e-50"));
        System.out.println(Character.isLetter('é') + " " + Character.isDigit('٣') + " " + Character.getNumericValue('٣') + " " + Character.isJavaIdentifierStart('$') + " " + Character.isJavaIdentifierPart('-') + " " + Character.isSpaceChar(' ') + " " + Character.isWhitespace(' ') + " " + Character.toUpperCase('ÿ') + " " + (int) Character.toLowerCase('İ') + " " + Character.isSurrogate('\uD83D') + " " + Character.toChars(0x1F600).length + " " + Character.charCount(0x1F600) + " " + Character.isAlphabetic('中') + " " + Character.getType('A') + " " + Character.MAX_RADIX + " " + Character.toString('q') + " " + Character.reverseBytes('ሴ') + " " + Character.isUpperCase('ǅ') + " " + Character.isTitleCase('ǅ') + " " + Character.isISOControl('\n') + " " + Character.isDefined(0x378));
        System.out.println(Boolean.parseBoolean("TRUE") + " " + Boolean.parseBoolean("yes") + " " + Boolean.parseBoolean(null) + " " + Boolean.valueOf("true") + " " + Boolean.logicalXor(true, false) + " " + Boolean.logicalAnd(true, false) + " " + Boolean.compare(true, false) + " " + Boolean.hashCode(true) + " " + Boolean.hashCode(false) + " " + Boolean.toString(false) + " " + Boolean.TRUE.compareTo(false));
    }
}
