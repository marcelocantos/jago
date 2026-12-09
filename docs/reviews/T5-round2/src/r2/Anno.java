package r2;

import java.util.List;

/** Type annotations, including one on each dimension of a new array. */
public class Anno {
    Object arr() {
        return new @Marks("comp") String @Marks("d0") [1] @Marks("d1") [2];
    }

    List<@Marks("arg") String> names() {
        return null;
    }

    <@Marks("tp") T> T id(T value) {
        return value;
    }
}
