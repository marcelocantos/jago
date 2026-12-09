package r2;

/** A compact constructor, an auxiliary constructor, and an explicit canonical constructor. */
public record Recs(int x, String y) {
    public Recs {
        y = y == null ? tick("compactNull") : y.trim();
    }

    public Recs(int x) {
        this(x, tick("aux"));
    }

    public int sum() {
        return x + y.length();
    }

    static String tick(String tag) {
        tag.length();
        return tag;
    }
}
