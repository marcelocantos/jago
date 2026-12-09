package stress;

public enum EnumCtor {
    A(1) {
        int extra() {
            return n;
        }
    },
    B(2, 3) {
        int extra() {
            return n + m;
        }
    };

    final int n;
    final int m;

    EnumCtor(int n) {
        this(n, 0);
    }

    EnumCtor(int n, int m) {
        this.n = n;
        this.m = m;
    }

    abstract int extra();
}
