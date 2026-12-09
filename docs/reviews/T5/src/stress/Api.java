package stress;

public interface Api {
    default int dflt() {
        return hidden() + 1;
    }

    static int stat() {
        return 2;
    }

    private int hidden() {
        return 3;
    }
}
