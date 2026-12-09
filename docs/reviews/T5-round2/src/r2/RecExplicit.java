package r2;

/** Canonical constructor written out, plus one that only delegates. */
public record RecExplicit(int x) {
    public RecExplicit(int x) {
        this.x = x + tick("explicitCanon");
    }

    public RecExplicit(String s) {
        this(s.length());
    }

    static int tick(String tag) {
        tag.length();
        return tag.length();
    }
}
