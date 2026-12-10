package cases.exception_noarg;

import java.util.EmptyStackException;
import java.util.concurrent.CancellationException;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeoutException;

// The no-argument constructors of the modelled exceptions: message and
// cause null, toString the class name alone, thrown and caught by a
// supertype, and a finally that returns over a throw (round 3, held
// case finally_throw).
public class Main {
    static void show(Throwable t) {
        System.out.println(t + " | " + t.getMessage() + " | " + t.getLocalizedMessage() + " | " + t.getCause()
                + " | " + (t instanceof RuntimeException) + " " + (t instanceof Error));
    }

    static int overridden() {
        try {
            throw new IllegalStateException();
        } finally {
            return 17;
        }
    }

    static String caught(int i) {
        try {
            switch (i) {
                case 0: throw new IllegalArgumentException();
                case 1: throw new UnsupportedOperationException();
                case 2: throw new ArithmeticException();
                case 3: throw new IndexOutOfBoundsException();
                case 4: throw new InterruptedException();
                case 5: throw new TimeoutException();
                default: throw new AssertionError();
            }
        } catch (RuntimeException e) {
            return "runtime " + e;
        } catch (Exception e) {
            return "checked " + e;
        } catch (Throwable e) {
            return "other " + e;
        }
    }

    public static void main(String[] args) {
        show(new Throwable());
        show(new Error());
        show(new IllegalArgumentException());
        show(new IllegalStateException());
        show(new UnsupportedOperationException());
        show(new NullPointerException());
        show(new ArithmeticException());
        show(new NegativeArraySizeException());
        show(new ArrayStoreException());
        show(new NumberFormatException());
        show(new InterruptedException());
        show(new IllegalMonitorStateException());
        show(new IllegalThreadStateException());
        show(new CloneNotSupportedException());
        show(new StackOverflowError());
        show(new LinkageError());
        show(new NoClassDefFoundError());
        show(new IndexOutOfBoundsException());
        show(new ArrayIndexOutOfBoundsException());
        show(new StringIndexOutOfBoundsException());
        show(new AssertionError());
        show(new CancellationException());
        show(new RejectedExecutionException());
        show(new EmptyStackException());
        show(new TimeoutException());
        System.out.println(overridden());
        for (int i = 0; i < 7; i++) {
            System.out.println(caught(i));
        }
        Throwable t = new IllegalStateException();
        t.initCause(new ArithmeticException());
        System.out.println(t.getCause() + " " + t);
    }
}
