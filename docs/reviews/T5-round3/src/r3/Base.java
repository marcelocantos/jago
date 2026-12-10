package r3;

/** Superclass for delegation and anonymous classes. */
class Base {
    Base() {}

    Base(int n) {
        Locals.use(n);
    }

    void m() {}
}
