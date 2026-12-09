package rev.r2;

public record Point(int x, int y) {
    public Point {
        try {
            Class.forName("java.lang.Record");
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(e);
        }
    }

    public Class<?> named() throws ClassNotFoundException {
        return Class.forName("java.awt.Point");
    }
}
