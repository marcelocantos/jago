package r4;

/** A pattern switch. Included to see which classes javac emits. */
public class Patterns {
    static int on(Object o) {
        return switch (o) {
            case String s -> s.length();
            case Integer i -> i;
            case Long l -> l.intValue();
            case null, default -> 0;
        };
    }
}
