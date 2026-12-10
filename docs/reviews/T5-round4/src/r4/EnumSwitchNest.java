package r4;

/** Enum switches in a static nested class, an inner class, an
 *  interface, and on an enum nested in this class. */
public class EnumSwitchNest {
    enum InnerEnum { A, B, C }

    static class Nested {
        static int on(Color c) {
            return switch (c) {
                case RED -> 1;
                case GREEN -> 2;
                case BLUE -> 3;
            };
        }

        static int onInner(InnerEnum e) {
            return switch (e) {
                case A -> 1;
                case B -> 2;
                case C -> 3;
            };
        }
    }

    class Inner {
        int on(Size s) {
            return switch (s) {
                case S -> 1;
                case M -> 2;
                case L -> 3;
            };
        }

        int onInner(InnerEnum e) {
            switch (e) {
                case A:
                    return 1;
                case B:
                    return 2;
                case C:
                    return 3;
                default:
                    return 0;
            }
        }
    }

    interface Face {
        default int on(Color c) {
            return switch (c) {
                case RED -> 1;
                case GREEN -> 2;
                case BLUE -> 3;
            };
        }
    }
}
