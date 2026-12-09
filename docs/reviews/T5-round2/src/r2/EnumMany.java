package r2;

/**
 * An enum with constant-specific bodies, three constructors, an instance
 * field initialiser, an instance block and a static block.
 */
public enum EnumMany {
    A(1) {
        {
            tick("Ainit");
        }

        @Override
        int kind() {
            return tick("Akind");
        }
    },
    B("x", 2) {
        @Override
        int kind() {
            return tick("Bkind");
        }
    },
    C(3);

    private final int n;
    private final int label = tick("enumField");

    {
        tick("enumBlock");
    }

    static {
        tick("enumStatic");
    }

    EnumMany(int n) {
        this(n, "d");
        tick("ctorInt");
    }

    EnumMany(int n, String s) {
        this.n = n + s.length();
        tick("ctorBoth");
    }

    EnumMany(String s, int n) {
        this.n = n + s.length();
        tick("ctorStr");
    }

    int kind() {
        return n + label;
    }

    static int tick(String tag) {
        return tag.length();
    }
}
