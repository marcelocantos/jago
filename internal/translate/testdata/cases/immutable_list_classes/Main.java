package cases.immutable_list_classes;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.stream.Collectors;
import java.util.stream.Stream;

// The classes of the JDK's immutable lists by size and by source:
// List.of and List.copyOf give List12 for one or two elements and ListN
// otherwise; Stream.toList gives ListN (nulls allowed) at every size;
// Collectors.toUnmodifiableList follows List.of (rt/jdbc D23).
public class Main {
    static String name(Object o) {
        return o.getClass().getName();
    }

    public static void main(String[] args) {
        System.out.println("of " + name(List.of()) + " " + name(List.of("a")) + " " + name(List.of("a", "b")) + " "
                + name(List.of("a", "b", "c")) + " " + name(List.of(new String[] {"a", "b"})));
        for (int n = 0; n <= 3; n++) {
            ArrayList<String> src = new ArrayList<>();
            for (int i = 0; i < n; i++) {
                src.add("e" + i);
            }
            List<String> copy = List.copyOf(src);
            List<String> streamed = src.stream().toList();
            List<String> collected = src.stream().collect(Collectors.toUnmodifiableList());
            System.out.println(n + " copyOf " + name(copy) + " " + copy + " | toList " + name(streamed) + " " + streamed
                    + " | toUnmodifiableList " + name(collected) + " | copyOf(toList) " + name(List.copyOf(streamed))
                    + " | copyOf(copyOf) " + (List.copyOf(copy) == copy));
        }
        List<String> withNull = Stream.of("x", null).toList();
        System.out.println(name(withNull) + " " + withNull + " " + name(List.copyOf(Arrays.asList("p", "q"))));
        try {
            List.copyOf(withNull);
        } catch (NullPointerException e) {
            System.out.println("copyOf with null: " + e.getClass().getName());
        }
    }
}
