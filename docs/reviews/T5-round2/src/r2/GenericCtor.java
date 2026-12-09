package r2;

/**
 * Generic constructors and a varargs constructor. Each erasure is distinct,
 * so a descriptor match has a unique candidate.
 */
public class GenericCtor {
    public final Object value;

    public <T> GenericCtor(T value) {
        this.value = value;
        tick("genT");
    }

    public <T extends Number> GenericCtor(T a, T b) {
        this.value = new Number[] {a, b};
        tick("genTT");
    }

    public GenericCtor(String head, int... rest) {
        this.value = head + rest.length;
        tick("varargs");
    }

    public GenericCtor(int n) {
        this.value = n;
        tick("plainInt");
    }

    static void tick(String tag) {
        tag.length();
    }
}
