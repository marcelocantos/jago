package cases.col_map_compute_merge;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        Map<String, String> m = new LinkedHashMap<>();
        m.put("present", "v1");
        m.put("nullVal", null);

        // computeIfAbsent: runs for absent AND for key mapped to null!
        System.out.println("cia absent: " + m.computeIfAbsent("absent", k -> "gen-" + k));
        System.out.println("cia nullVal: " + m.computeIfAbsent("nullVal", k -> "filled-" + k));
        System.out.println("cia present: " + m.computeIfAbsent("present", k -> "SHOULD_NOT_RUN"));
        System.out.println("cia returns null: " + m.computeIfAbsent("stillAbsent", k -> null) + " contains=" + m.containsKey("stillAbsent"));
        System.out.println("after cia: " + m);

        // computeIfPresent: does NOT run for key mapped to null!
        m.put("n2", null);
        System.out.println("cip n2: " + m.computeIfPresent("n2", (k, v) -> "NOPE") + " contains=" + m.containsKey("n2"));
        System.out.println("cip present->null removes: " + m.computeIfPresent("present", (k, v) -> null) + " contains=" + m.containsKey("present"));
        System.out.println("cip absent: " + m.computeIfPresent("missing", (k, v) -> "NOPE"));

        // compute: returning null removes existing key, does NOT insert absent key
        System.out.println("comp absent->null: " + m.compute("noKey", (k, v) -> null) + " contains=" + m.containsKey("noKey"));
        System.out.println("comp n2->val: " + m.compute("n2", (k, v) -> "was-" + v));
        System.out.println("comp n2->null removes: " + m.compute("n2", (k, v) -> null) + " contains=" + m.containsKey("n2"));

        // merge: when existing value is null, does NOT call remappingFunction!
        m.put("mNull", null);
        System.out.println("merge on null val: " + m.merge("mNull", "newV", (old, nw) -> "SHOULD_NOT_CALL"));
        System.out.println("merge on existing: " + m.merge("mNull", "add", (old, nw) -> old + "+" + nw));
        System.out.println("merge returning null removes: " + m.merge("mNull", "x", (old, nw) -> null) + " contains=" + m.containsKey("mNull"));
        try {
            m.merge("k", null, (a, b) -> a);
        } catch (NullPointerException e) {
            System.out.println("merge null value: " + e.getClass().getSimpleName());
        }

        // putIfAbsent & replace & getOrDefault with null value
        m.put("z", null);
        System.out.println("getOrDef on null val: " + m.getOrDefault("z", "def"));
        System.out.println("putIfAbsent on null val: prev=" + m.putIfAbsent("z", "Z") + " now=" + m.get("z"));
        System.out.println("replace(k,old,new): " + m.replace("z", "WRONG", "X") + " " + m.replace("z", "Z", "Z2") + " now=" + m.get("z"));
        m.replaceAll((k, v) -> v == null ? "NULL" : v.toUpperCase());
        System.out.println("final: " + m);
    }
}
