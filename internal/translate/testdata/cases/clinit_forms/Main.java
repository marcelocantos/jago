package cases.clinit_forms;

import java.util.function.IntSupplier;
import java.util.function.Supplier;

// Class initialisation against operand evaluation for the forms the
// clinit generator does not cross (round 4, finding 1): a qualified
// inner-class creation (the instruction initialises the class before
// the outer instance and the arguments), an anonymous subclass with
// arguments, a local class with a static field, a constructor
// reference, a static nested class reached from a lambda, and a
// failing initialiser seen again through NoClassDefFoundError.
public class Main {
    static final StringBuilder log = new StringBuilder();

    static int note(String s, int v) {
        log.append(s).append(' ');
        return v;
    }

    static Main outer() {
        note("outer", 0);
        return new Main();
    }

    class Inner {
        static int s = note("init-Inner", 1);
        int w;

        Inner(int x) {
            w = x;
            note("Inner(" + x + ")", 0);
        }
    }

    static class Base {
        static int b = note("init-Base", 2);
        int v;

        Base(int x) {
            v = x;
            note("Base(" + x + ")", 0);
        }
    }

    static class Lazy {
        static int z = note("init-Lazy", 3);

        static int get() {
            return z;
        }
    }

    static class Made {
        static int m = note("init-Made", 4);
        int k;

        Made() {
            k = 9;
            note("Made()", 0);
        }
    }

    static class Broken {
        static int n = Integer.parseInt("x" + note("init-Broken", 5));

        Broken(int x) {
        }
    }

    static void flush(String what) {
        System.out.println(what + ": " + log.toString().trim());
        log.setLength(0);
    }

    public static void main(String[] args) {
        Inner in = outer().new Inner(note("arg", 7));
        flush("qualified inner " + in.w);
        Base anon = new Base(note("arg", 8)) {
            @Override
            public String toString() {
                return "anon " + v;
            }
        };
        flush("anonymous " + anon);
        class Local {
            static int l = note("init-Local", 6);
            final int q;

            Local(int x) {
                q = x;
            }
        }
        Local lc = new Local(note("arg", 5));
        flush("local " + lc.q + " " + Local.l);
        Supplier<Made> ctor = Made::new;
        flush("ctor ref made");
        Made made = ctor.get();
        flush("ctor ref called " + made.k);
        IntSupplier lazy = () -> Lazy.get() + note("after", 1);
        flush("lambda made");
        int got = lazy.getAsInt();
        flush("lambda called " + got);
        for (int i = 0; i < 2; i++) {
            try {
                new Broken(note("arg", i));
            } catch (Throwable t) {
                String c = t.getCause() == null ? "" : " cause " + t.getCause().getClass().getName();
                flush("broken " + i + " " + t.getClass().getName() + ": " + t.getMessage() + c);
            }
        }
    }
}
