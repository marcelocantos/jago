package r4;

/** A sealed class and the types it permits. */
public sealed class Sealed permits Circle, Rect, Open {
    public int k() {
        return 0;
    }
}

final class Circle extends Sealed {
    @Override
    public int k() {
        return 1;
    }
}

final class Rect extends Sealed {
    private final int w;

    Rect(int w) {
        this.w = w;
    }

    @Override
    public int k() {
        return w;
    }
}

non-sealed class Open extends Sealed {
    @Override
    public int k() {
        return 3;
    }
}
