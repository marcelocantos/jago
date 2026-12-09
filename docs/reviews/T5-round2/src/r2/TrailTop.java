package r2;

/**
 * Top-level constructors that differ only by a trailing parameter.
 * Round 1 attached one tree to every compiled constructor it was a
 * suffix of; these two must stay apart.
 */
public class TrailTop {
    public final int n;

    public TrailTop(int n) {
        this.n = n;
        tick("topInt");
    }

    public TrailTop(int n, int extra) {
        this.n = n + extra;
        tick("topIntInt");
    }

    static void tick(String tag) {
        tag.length();
    }
}
