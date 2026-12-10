package cases.throwable_causes;

import java.io.IOException;

/** Exceptions made with a cause, a message and both: what they print. */
public class Main {
    static void show(Throwable t) {
        Throwable c = t.getCause();
        System.out.println(t + " | " + t.getMessage() + " | " + (c == null ? "no cause" : c.toString()));
    }

    public static void main(String[] args) {
        IllegalStateException root = new IllegalStateException("root");
        show(new IOException());
        show(new IOException("plain"));
        show(new IOException("with cause", root));
        show(new IOException(root));
        show(new IOException((Throwable) null));
        show(new IOException("null cause", null));
        try {
            throw new IOException("thrown", new RuntimeException("inner"));
        } catch (IOException e) {
            show(e);
        }
    }
}
