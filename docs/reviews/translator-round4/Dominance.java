class Dominance {
    static int classify(Object value) {
        return switch (value) {
            case Object first -> 1;
            case String later -> 2;
        };
    }
}
