package r4;

/** Bridges: a generic override and a covariant return, on a class
 *  and on an interface implementation. */
class Box<T> {
    T id(T t) {
        return t;
    }

    Box<T> self() {
        return this;
    }
}

public class Bridges extends Box<String> {
    @Override
    String id(String s) {
        return s;
    }

    @Override
    Bridges self() {
        return this;
    }
}

interface Id<T> {
    T id(T t);
}

class IdImpl implements Id<String> {
    public String id(String s) {
        return s;
    }
}
