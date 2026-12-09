package r2;

/** One field constant of every kind {@code Symbol.Constant} claims to decode. */
public final class Consts {
    public static final int INEG = -42;
    public static final int IMIN = Integer.MIN_VALUE;
    public static final boolean FLAG = true;
    public static final boolean NO = false;
    public static final String ODD = "a\"b\\c\n\u0001\u2028🙂";
    public static final String BLOCK = """
            line "q"
            next
            """;
    public static final long LMIN = Long.MIN_VALUE;
    public static final long LNEG = -1L;
    public static final double NEGZ = -0.0d;
    public static final double NAN = Double.NaN;
    public static final double POSINF = Double.POSITIVE_INFINITY;
    public static final float FNEG = -1.5f;
    public static final char QUOTE = '\'';
    public static final char NUL = '\0';
    public static final byte B = 3;
    public static final short SH = 4;

    private Consts() {}
}
