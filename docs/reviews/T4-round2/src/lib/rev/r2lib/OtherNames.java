package rev.r2lib;

// A compile-time constant (javac may inline it) and a static final that
// is assigned in <clinit> (javac must emit getstatic).
public class OtherNames {
    public static final String COMPILE_TIME = "java.lang.Math";
    public static final String NOT_FOLDED;
    static {
        NOT_FOLDED = "java.lang.Thread";
    }
}
