package r4;

/** Assertions. javac emits `$assertionsDisabled` and a call to
 *  Class.desiredAssertionStatus. */
public class Asserts {
    static int pos(int n) {
        assert n > 0 : "pos " + n;
        return n;
    }

    static {
        assert Boolean.TRUE;
    }

    int inst(int n) {
        assert n >= 0;
        return n;
    }
}
