package r4;

/** Superclass for anonymous classes with three constructor arguments. */
public class Base {
    public final int a;
    public final String b;
    public final long c;

    public Base(int a, String b, long c) {
        this.a = a;
        this.b = b;
        this.c = c;
    }

    public int sum() {
        return a + b.length() + (int) c;
    }
}
