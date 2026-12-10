package ref;

import java.util.function.IntSupplier;

/** Method references to private members. Release 8 lowers them to
 *  lambdas that call access$. */
public class Ref {
    private void hidden() {}

    private int n = 1;

    private Ref(int n) {
        this.n = n;
    }

    public Ref() {}

    private static void stat() {}

    public class Inner {
        public Runnable method() {
            return Ref.this::hidden;
        }

        public Runnable ctor() {
            return () -> new Ref(2);
        }

        public IntSupplier field() {
            return () -> n;
        }

        public Runnable statRef() {
            return Ref::stat;
        }
    }

    public static class Nested {
        public Runnable method(Ref o) {
            return o::hidden;
        }

        public java.util.function.Supplier<Ref> ctor() {
            return () -> new Ref(3);
        }

        public Runnable statRef() {
            return Ref::stat;
        }
    }
}
