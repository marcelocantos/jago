package r3;

/** Enum constants with bodies, three constructors, a static block. */
enum Kind {
    A(1) {
        int k() {
            return tick("Akind");
        }
    },
    B("b") {
        int k() {
            return tick("Bkind");
        }
    },
    C(1, "c") {
        int k() {
            return tick("Ckind");
        }
    };

    Kind(int n) {
        tick("Kint");
        use(n);
    }

    Kind(String s) {
        this(s.length());
        tick("Kstr");
    }

    Kind(int n, String s) {
        this(n);
        tick("Kboth");
        use(s.length());
    }

    static {
        tick("Kstatic");
    }

    int k() {
        return 0;
    }

    static int tick(String s) {
        return s.length();
    }

    static int use(int n) {
        return n;
    }
}
