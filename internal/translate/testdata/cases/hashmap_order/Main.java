package cases.hashmap_order;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Set;

public class Main {
    static class Key {
        final String name;
        final int hash;

        Key(String name, int hash) {
            this.name = name;
            this.hash = hash;
        }

        @Override
        public int hashCode() {
            return hash;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Key k && k.name.equals(name);
        }

        @Override
        public String toString() {
            return name;
        }
    }

    public static void main(String[] args) {
        Map<String, Integer> m = new HashMap<>();
        String[] words = {"banana", "apple", "cherry", "date", "elderberry", "fig", "grape", "honeydew",
            "kiwi", "lemon", "mango", "nectarine", "orange", "papaya", "quince", "raspberry", "strawberry"};
        for (int i = 0; i < words.length; i++) {
            m.put(words[i], i);
            if (i == 11 || i == 12) {
                System.out.println(m);
            }
        }
        System.out.println(m);
        System.out.println(m.keySet());
        System.out.println(m.values());
        m.remove("apple");
        m.remove("mango");
        m.put("apple", 99);
        m.put("zucchini", 100);
        System.out.println(m);
        for (Map.Entry<String, Integer> e : m.entrySet()) {
            if (e.getValue() % 2 == 0) {
                e.setValue(-e.getValue());
            }
        }
        System.out.println(m);
        Map<Integer, String> ints = new HashMap<>();
        for (int i = 40; i > 0; i -= 3) {
            ints.put(i * 7, "v" + i);
        }
        System.out.println(ints);
        ints.put(-5, "neg");
        ints.put(1 << 20, "big");
        ints.put(65536 + 3, "spread");
        ints.put(null, "nullkey");
        System.out.println(ints);
        System.out.println(ints.get(null) + " " + ints.containsKey(null));
        Map<Key, String> collide = new HashMap<>();
        collide.put(new Key("a", 1), "A");
        collide.put(new Key("b", 17), "B");
        collide.put(new Key("c", 1), "C");
        collide.put(new Key("d", 33), "D");
        collide.put(new Key("e", 17), "E");
        System.out.println(collide);
        collide.remove(new Key("a", 1));
        collide.put(new Key("a", 1), "A2");
        System.out.println(collide);
        for (int i = 0; i < 12; i++) {
            collide.put(new Key("x" + i, 49 + 16 * i), "X");
        }
        System.out.println(collide);
        Map<Key, Integer> computed = new HashMap<>();
        computed.put(new Key("p", 5), 1);
        computed.computeIfAbsent(new Key("q", 21), k -> 2);
        computed.merge(new Key("r", 37), 3, Integer::sum);
        computed.compute(new Key("s", 53), (k, v) -> 4);
        computed.putIfAbsent(new Key("t", 69), 5);
        System.out.println(computed);
        Map<String, Integer> viaCompute = new HashMap<>();
        for (int i = 0; i < 14; i++) {
            viaCompute.computeIfAbsent("key" + i, k -> k.length());
        }
        System.out.println(viaCompute);
        Map<String, Integer> viaPut = new HashMap<>();
        for (int i = 0; i < 14; i++) {
            viaPut.put("key" + i, 4);
        }
        System.out.println(viaPut);
        Map<String, Integer> sized = new HashMap<>(4);
        for (String w : words) {
            sized.put(w, w.length());
        }
        System.out.println(sized);
        Map<String, Integer> copy = new HashMap<>(sized);
        System.out.println(copy);
        Map<String, Integer> merged = new HashMap<>();
        merged.put("seed", 0);
        merged.putAll(sized);
        System.out.println(merged);
        Set<String> set = new HashSet<>();
        for (String w : words) {
            set.add(w);
        }
        System.out.println(set);
        Set<String> fromList = new HashSet<>(List.of(words));
        System.out.println(fromList);
        Set<Integer> intSet = new HashSet<>();
        for (int i = 0; i < 20; i++) {
            intSet.add(i * 31 % 17 * 100);
        }
        System.out.println(intSet);
        Iterator<String> it = set.iterator();
        while (it.hasNext()) {
            if (it.next().length() > 5) {
                it.remove();
            }
        }
        System.out.println(set);
        set.removeIf(w -> w.startsWith("f"));
        System.out.println(set + " " + set.contains("date") + " " + set.size());
        System.out.println(m.hashCode() + " " + set.hashCode() + " " + m.equals(new HashMap<>(m)));
        List<Character> chars = new ArrayList<>();
        Map<Character, Integer> freq = new HashMap<>();
        for (char c : "the quick brown fox jumps over the lazy dog".toCharArray()) {
            freq.merge(c, 1, Integer::sum);
        }
        System.out.println(freq);
        Map<Long, Double> longs = new HashMap<>();
        longs.put(1L << 40, 1.5);
        longs.put(-1L, 2.5);
        longs.put(123456789012345L, 3.5);
        System.out.println(longs);
        Map<Double, Boolean> doubles = new HashMap<>();
        doubles.put(1.5, true);
        doubles.put(-0.0, false);
        doubles.put(0.0, true);
        doubles.put(Double.NaN, false);
        doubles.put(1e100, true);
        System.out.println(doubles);
        Map<Boolean, String> bools = new HashMap<>();
        bools.put(true, "t");
        bools.put(false, "f");
        System.out.println(bools);
        Map<Object, Object> mixed = new HashMap<>();
        mixed.put("s", 1);
        mixed.put(1, "s");
        mixed.put('c', 2L);
        mixed.put(2L, 'c');
        mixed.put(List.of(1, 2), Set.of());
        System.out.println(mixed);
    }
}
