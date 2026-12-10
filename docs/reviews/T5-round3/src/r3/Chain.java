package r3;

/** super(...) and this(...) with calls in the arguments. */
public class Chain extends Base {
    Chain(String s) {
        super(s.length());
        tick("superArg");
    }

    Chain(int n) {
        this(Integer.toString(n));
        tick("afterThis");
    }

    Chain() {
        this(1);
    }

    static int tick(String s) {
        return s.length();
    }
}
