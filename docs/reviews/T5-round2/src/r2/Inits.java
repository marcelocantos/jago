package r2;

/**
 * Instance blocks interleaved with field initialisers, a constructor that
 * calls super(...) and one that calls this(...), a static block, and
 * initialisers that contain a lambda and an anonymous class.
 */
public class Inits extends Base {
    private final int a = tick("fieldA");

    {
        tick("block1");
    }

    private final int b = tick("fieldB");

    {
        tick("block2");
    }

    private static final int s1 = tick("staticField1");

    static {
        tick("staticBlock");
    }

    private static final int s2 = tick("staticField2");

    private final Runnable lambda = () -> tick("inLambda");

    private final Object anon = new Object() {
        final int f = tick("inAnonField");

        {
            tick("inAnonInit");
        }

        void buried() {
            tick("inAnonMethod");
        }
    };

    public Inits() {
        super(tick("superArg"));
        tick("body");
    }

    public Inits(int ignored) {
        this();
        tick("delegatingBody");
    }

    public static int staticValues() {
        return s1 + s2;
    }

    public int instanceValues() {
        lambda.run();
        return a + b + anon.hashCode();
    }

    static int tick(String tag) {
        return tag.length();
    }
}
