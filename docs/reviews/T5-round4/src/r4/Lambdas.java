package r4;

import java.io.Serializable;
import java.util.function.IntSupplier;
import java.util.function.Supplier;

/** Serializable lambdas and a method reference. javac emits
 *  `$deserializeLambda$` for the serializable ones. */
public class Lambdas {
    static int tick(int n) {
        return n;
    }

    static Runnable serializable() {
        int a = 1;
        String b = "b";
        return (Runnable & Serializable) () -> tick(a + b.length());
    }

    static Supplier<String> ref() {
        return (Supplier<String> & Serializable) "hi"::toUpperCase;
    }

    static IntSupplier local(int n) {
        int m = n + 1;
        return () -> n + m + tick(n);
    }
}
