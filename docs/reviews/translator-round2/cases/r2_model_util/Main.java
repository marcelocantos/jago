package cases.r2_model_util;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Optional;
import java.util.TreeMap;
import java.util.regex.Pattern;

/** Model sample, util members round 1 did not call. */
public class Main {
    public static void main(String[] args) {
        List<String> xs = new ArrayList<>(List.of("b", "a", "b"));
        Collections.reverse(xs);
        System.out.println("rev " + xs + " freq " + Collections.frequency(xs, "b"));
        System.out.println("copies " + Collections.nCopies(3, "q"));
        System.out.println("empty " + Collections.emptyList().size());
        int[] src = {1, 2, 3};
        System.out.println("copy " + Arrays.toString(Arrays.copyOf(src, 5)) + " " + Arrays.toString(Arrays.copyOfRange(src, 1, 3)));
        TreeMap<Integer, String> tm = new TreeMap<>();
        tm.put(2, "b");
        tm.put(5, "e");
        tm.put(3, "c");
        System.out.println("first " + tm.firstKey() + " ceil " + tm.ceilingEntry(4));
        System.out.println("opt " + Optional.of("ab").filter(s -> s.length() > 1).orElse("no"));
        System.out.println("def " + tm.getOrDefault(9, "missing"));
        tm.computeIfAbsent(1, k -> "a");
        System.out.println("cia " + tm.get(1));
        xs.removeIf(s -> s.equals("a"));
        System.out.println("rm " + xs);
        var j = new java.util.StringJoiner(",", "[", "]");
        System.out.println("join " + j.add("a").add("b"));
        System.out.println("split " + Arrays.toString(Pattern.compile("[,;]").split("a,b;c")));
        System.out.println("else " + java.util.Objects.requireNonNullElse(null, "d"));
        System.out.println("min " + Collections.min(List.of(3, 1, 2)) + " max " + Collections.max(List.of(3, 1, 2)));
    }
}
