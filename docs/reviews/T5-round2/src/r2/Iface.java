package r2;

/**
 * An interface has no static block (javac rejects one). Its static
 * initialisation is a field initialiser, which the compiler still folds
 * into {@code <clinit>}.
 */
public interface Iface {
    int A = tick("ifaceField");

    static int tick(String tag) {
        tag.length();
        return tag.length();
    }

    static void run() {
        tick("ifaceMethod");
    }
}
