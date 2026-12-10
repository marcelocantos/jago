package base;

public class Super {
    protected int n;

    protected Super(int n) {
        this.n = n;
    }

    protected void hook() {}

    protected int bump(int d) {
        return n += d;
    }

    protected static void stat() {}
}
