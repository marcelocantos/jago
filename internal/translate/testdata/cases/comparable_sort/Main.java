package cases.comparable_sort;

import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;

public class Main {
    static class Version implements Comparable<Version> {
        final int major, minor;
        final String tag;

        Version(int major, int minor, String tag) {
            this.major = major;
            this.minor = minor;
            this.tag = tag;
        }

        @Override
        public int compareTo(Version o) {
            if (major != o.major) {
                return Integer.compare(major, o.major);
            }
            return Integer.compare(minor, o.minor);
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Version v && v.major == major && v.minor == minor;
        }

        @Override
        public int hashCode() {
            return major * 100 + minor;
        }

        @Override
        public String toString() {
            return major + "." + minor + (tag == null ? "" : "-" + tag);
        }
    }

    static class ByTag implements Comparator<Version> {
        @Override
        public int compare(Version a, Version b) {
            return String.valueOf(a.tag).compareTo(String.valueOf(b.tag));
        }
    }

    public static void main(String[] args) {
        List<Version> vs = new ArrayList<>(List.of(new Version(2, 1, "b"), new Version(1, 9, "z"), new Version(2, 0, null), new Version(1, 9, "a"), new Version(10, 0, "c")));
        Collections.sort(vs);
        System.out.println(vs);
        vs.sort(new ByTag());
        System.out.println(vs);
        vs.sort(new ByTag().reversed().thenComparing(Comparator.naturalOrder()));
        System.out.println(vs);
        vs.sort(Comparator.comparing((Version v) -> v.minor).thenComparing(v -> v.major, Comparator.reverseOrder()));
        System.out.println(vs);
        vs.sort(Comparator.comparing(v -> v.tag, Comparator.nullsFirst(Comparator.reverseOrder())));
        System.out.println(vs);
        System.out.println(Collections.max(vs) + " " + Collections.min(vs) + " " + Collections.max(vs, new ByTag()) + " " + vs.get(0).compareTo(vs.get(1)) + " " + new Version(1, 9, "q").equals(new Version(1, 9, "r")));
        TreeSet<Version> set = new TreeSet<>(vs);
        System.out.println(set + " " + set.size() + " " + set.first() + " " + set.ceiling(new Version(2, 0, "x")) + " " + set.contains(new Version(1, 9, "other")));
        Map<Version, String> map = new TreeMap<>(Comparator.reverseOrder());
        for (Version v : vs) {
            map.merge(v, String.valueOf(v.tag), (x, y) -> x + "+" + y);
        }
        System.out.println(map);
        Comparable<Version> c = new Version(3, 3, null);
        System.out.println(c.compareTo(new Version(3, 4, null)));
        List<String> words = new ArrayList<>(List.of("banana", "Apple", "cherry", "apple", "Banana"));
        Collections.sort(words);
        System.out.println(words);
        words.sort(String.CASE_INSENSITIVE_ORDER);
        System.out.println(words);
        words.sort(Comparator.comparing(String::length).thenComparing(Comparator.reverseOrder()));
        System.out.println(words);
        words.sort(Comparator.comparingInt((String w) -> w.charAt(1)).reversed());
        System.out.println(words);
        List<Integer> nums = new ArrayList<>(List.of(5, -3, 12, 0, -3, 7));
        nums.sort(Comparator.comparing(Math::abs));
        System.out.println(nums);
        nums.sort(Collections.reverseOrder());
        System.out.println(nums + " " + Collections.frequency(nums, -3));
        try {
            List<Object> mixed = new ArrayList<>(List.of("a", 1));
            Collections.sort((List) mixed);
        } catch (ClassCastException e) {
            System.out.println("mixed types");
        }
    }
}
