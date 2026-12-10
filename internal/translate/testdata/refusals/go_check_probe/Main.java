package cases.go_check_probe;

import fakepack.Ledger;
import java.util.function.IntSupplier;

// The model entries of Ledger.missingGo, wrongType and notGo are wrong
// on purpose: the Go they expand to does not type-check (a method the
// Go type does not have; a slice where a string is declared) or does not
// parse. The translator checks what it emitted: each method that uses
// one is a stub with a diagnostic of kind "internal" naming this file and
// the method's line, and the methods around it are translated.
public class Main {
    static final Ledger LEDGER = new Ledger("probe");

    static int fine(int a) {
        return a + LEDGER.name().length();
    }

    static int missing() {
        return LEDGER.missingGo() + 1;
    }

    static String wrong() {
        return LEDGER.wrongType();
    }

    static int unparsable() {
        return LEDGER.notGo();
    }

    // The bad call is inside a lambda: the method that holds the lambda
    // is the unit.
    static IntSupplier inLambda() {
        return () -> LEDGER.missingGo() * 2;
    }

    static int callsMissing() {
        return missing() + 1;
    }

    static int alsoFine(int a) {
        return fine(a) * 2;
    }

    class Inner {
        int missingToo() {
            return LEDGER.missingGo();
        }

        int fineToo() {
            return 5;
        }
    }

    public static void main(String[] args) {
        System.out.println(alsoFine(3));
    }
}
