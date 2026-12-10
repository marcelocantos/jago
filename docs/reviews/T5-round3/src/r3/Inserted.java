package r3;

import java.util.List;

/** Calls the compiler inserts: boxing, unboxing, foreach, try-with-resources, concat. */
public class Inserted implements AutoCloseable {
    void box() {
        Object o = 1;
        int n = (Integer) o;
        use(n);
        use(o);
    }

    void each(List<String> xs) {
        for (String s : xs) {
            tick(s);
        }
    }

    void run() throws Exception {
        try (Inserted i = new Inserted()) {
            i.tick("body");
        }
    }

    void concat(String a, String b) {
        String s = a + b + 1;
        tick(s);
    }

    public void close() {
        tick("close");
    }

    void tick(String s) {}

    static void use(Object o) {
        o.hashCode();
    }
}
