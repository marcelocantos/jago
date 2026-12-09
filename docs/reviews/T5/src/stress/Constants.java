package stress;

public final class Constants {
    public static final long LMIN = -9223372036854775808L;
    public static final long LNEG = -1L;
    public static final double NEG_ZERO = -0.0d;
    public static final double POS_ZERO = 0.0d;
    public static final double NAN = 0.0d / 0.0d;
    public static final float FNEG = -1.5f;
    public static final char QUOTE = '\'';
    public static final char NUL = '\u0000';
    public static final int INEG = -42;
    public static final boolean FLAG = true;
    public static final String ODD = "a\"b\\c\n\u0001\u2028\uD83D\uDE00";
    public static final String BLOCK = """
            line "quoted"
            \u0001
            """;

    private Constants() {}
}
