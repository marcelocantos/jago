package cases.r2_svc_parallel;

import java.util.stream.Stream;

/** parallel() is outside the model. A diagnostic, not a nondeterministic run. */
public class Main {
    public static void main(String[] args) {
        System.out.println(Stream.of(1, 2, 3).parallel().toList());
    }
}
