package r4;

/** Enum switches over two enums, plus an anonymous class so the
 *  switch-map class is not the only `$` class in the file. */
enum Color { RED, GREEN, BLUE }

enum Size { S, M, L }

public class Switches {
    static int onColor(Color c) {
        return switch (c) {
            case RED -> 1;
            case GREEN -> 2;
            case BLUE -> 3;
        };
    }

    static int onSize(Size s) {
        return switch (s) {
            case S -> 1;
            case M -> 2;
            case L -> 3;
        };
    }

    static int statement(Color c) {
        switch (c) {
            case RED:
                return 1;
            case GREEN:
                return 2;
            case BLUE:
                return 3;
            default:
                return 0;
        }
    }

    static Object anon() {
        return new Base(1, "a", 2L) {
            int v() {
                return sum();
            }
        };
    }
}
