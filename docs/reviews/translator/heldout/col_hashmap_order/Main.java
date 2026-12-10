package cases.col_hashmap_order;

import java.util.*;

public class Main {
    enum Color { RED, GREEN, BLUE, YELLOW }
    record Pair(String a, int b) {}

    public static void main(String[] args) {
        // 1. Colliding string hashes: "Aa" & "BB" have hashCode 2112
        Map<String, Integer> collide = new HashMap<>();
        String[] cs = {"Aa", "BB", "AaAa", "BBBB", "AaBB", "BBAa", "C", "D", "E", "F", "G", "H", "I", "J", "K"};
        for (int i = 0; i < cs.length; i++) collide.put(cs[i], i);
        System.out.println("collide=" + new ArrayList<>(collide.keySet()));
        collide.remove("BB");
        collide.remove("AaBB");
        collide.put("BB", 99);
        System.out.println("collide-after=" + new ArrayList<>(collide.keySet()));

        // 2. Integer keys beyond table size (growth from 16 -> 32 -> 64)
        Map<Integer, String> ints = new HashMap<>();
        for (int i = -10; i < 40; i++) ints.put(i * 3, "v" + i);
        System.out.println("ints=" + new ArrayList<>(ints.keySet()));

        // 3. Long keys (hash spreading + high bits XOR)
        Map<Long, String> longs = new HashMap<>();
        long[] lks = {0L, 1L, -1L, 1L << 32, (1L << 32) + 1, 0x123456789ABCDEF0L, Long.MIN_VALUE, Long.MAX_VALUE, 100L, 200L};
        for (long k : lks) longs.put(k, "L" + k);
        System.out.println("longs=" + new ArrayList<>(longs.keySet()));

        // 4. Records and mixed keys
        Map<Object, String> mixed = new HashMap<>();
        mixed.put(null, "null");
        mixed.put(new Pair("x", 1), "p1");
        mixed.put(new Pair("y", 2), "p2");
        mixed.put(42, "i42");
        mixed.put("str", "s");
        System.out.println("mixed=" + new ArrayList<>(mixed.entrySet()));

        // 5. putAll and copy constructors with different capacities
        Map<String, Integer> cap4 = new HashMap<>(4);
        cap4.putAll(collide);
        System.out.println("cap4=" + new ArrayList<>(cap4.keySet()));

        Map<String, Integer> cap32 = new HashMap<>(32);
        cap32.putAll(collide);
        System.out.println("cap32=" + new ArrayList<>(cap32.keySet()));

        Map<String, Integer> copy = new HashMap<>(collide);
        System.out.println("copy=" + new ArrayList<>(copy.keySet()));

        // 6. HashSet order through removal and re-insertion
        Set<Integer> hs = new HashSet<>();
        for (int i = 0; i < 25; i++) hs.add(i * 7);
        hs.remove(14);
        hs.remove(70);
        hs.add(14);
        System.out.println("hashset=" + new ArrayList<>(hs));
    }
}
