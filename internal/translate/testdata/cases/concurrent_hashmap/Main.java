package cases.concurrent_hashmap;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicInteger;

public class Main {
    static class Key {
        final int id;
        final int hash;

        Key(int id, int hash) {
            this.id = id;
            this.hash = hash;
        }

        @Override
        public int hashCode() {
            return hash;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Key k && k.id == id;
        }

        @Override
        public String toString() {
            return "k" + id;
        }
    }

    public static void main(String[] args) throws InterruptedException {
        // Iteration order: table order, with ConcurrentHashMap's own
        // resize points (it differs from HashMap's).
        Map<String, Integer> chm = new ConcurrentHashMap<>();
        Map<String, Integer> hm = new HashMap<>();
        String[] words = "the quick brown fox jumps over the lazy dog while seven wizards quietly boxed jumping zebras and vexed many daft quacks".split(" ");
        for (int i = 0; i < words.length; i++) {
            chm.put(words[i], i);
            hm.put(words[i], i);
            if (i == 10 || i == 11 || i == 12) {
                System.out.println(i + " " + chm + " " + chm.equals(hm));
            }
        }
        System.out.println(chm);
        System.out.println(chm.keySet() + " " + chm.values() + " " + chm.size() + " " + chm.hashCode() + " " + chm.equals(hm) + " " + hm.equals(chm));
        StringBuilder order = new StringBuilder();
        for (Map.Entry<String, Integer> e : chm.entrySet()) {
            order.append(e.getKey()).append('=').append(e.getValue()).append(';');
        }
        System.out.println(order);

        // Sizes and growth with integer keys.
        for (int n : new int[] {11, 12, 13, 24, 25, 48, 100}) {
            Map<Integer, Integer> m = new ConcurrentHashMap<>();
            for (int i = 0; i < n; i++) {
                m.put(i * 37 + (i % 3) * 1024, i);
            }
            System.out.println(n + ": " + m.keySet());
        }
        System.out.println(new ConcurrentHashMap<>(Map.of(1, "a")).keySet() + " " + new ConcurrentHashMap<Integer, String>(64).isEmpty());
        Map<Integer, String> presized = new ConcurrentHashMap<>(4);
        Map<Integer, String> copied = new ConcurrentHashMap<>(new TreeMap<>(Map.of(33, "a", 17, "b", 49, "c", 1, "d", 65, "e", 81, "f", 97, "g", 113, "h", 129, "i", 145, "j")));
        for (int i = 0; i < 12; i++) {
            presized.put(i * 17 + 1, "v" + i);
        }
        System.out.println(presized + " " + copied);
        Map<Integer, String> viaPutAll = new ConcurrentHashMap<>();
        viaPutAll.putAll(new TreeMap<>(copied));
        viaPutAll.put(161, "k");
        viaPutAll.put(16, "l");
        System.out.println(viaPutAll);

        // Colliding keys: bins and their order across resizes.
        Map<Key, String> collide = new ConcurrentHashMap<>();
        for (int i = 0; i < 12; i++) {
            collide.put(new Key(i, (i % 4) * 16 + 5), "v" + i);
        }
        System.out.println(collide);
        collide.remove(new Key(4, 5));
        collide.put(new Key(4, 5), "again");
        collide.merge(new Key(20, 37), "m", String::concat);
        collide.computeIfAbsent(new Key(21, 5), k -> "c" + k.id);
        System.out.println(collide + " " + collide.size());

        // The atomic map operations.
        ConcurrentMap<String, Integer> counts = new ConcurrentHashMap<>();
        System.out.println(counts.putIfAbsent("a", 1) + " " + counts.putIfAbsent("a", 2) + " " + counts.get("a") + " " + counts.getOrDefault("z", -1) + " " + counts.replace("a", 5) + " " + counts.replace("zz", 5) + " " + counts.replace("a", 5, 6) + " " + counts.replace("a", 5, 7) + " " + counts.remove("a", 0) + " " + counts.remove("a", 6) + " " + counts.remove("a") + " " + counts.isEmpty());
        System.out.println(counts.merge("x", 1, Integer::sum) + " " + counts.merge("x", 1, Integer::sum) + " " + counts.compute("x", (k, v) -> v == null ? 100 : v * 10) + " " + counts.compute("y", (k, v) -> v == null ? 100 : v * 10) + " " + counts.computeIfAbsent("x", k -> 0) + " " + counts.computeIfAbsent("w", k -> 7) + " " + counts.computeIfPresent("w", (k, v) -> v + 1) + " " + counts.computeIfPresent("none", (k, v) -> 1) + " " + counts.compute("y", (k, v) -> null) + " " + counts.merge("w", 0, (a, b) -> null) + " " + counts.computeIfAbsent("gone", k -> null) + " " + counts);
        System.out.println(counts.containsKey("x") + " " + counts.containsValue(20) + " " + counts.containsValue(21) + " " + ((ConcurrentHashMap<String, Integer>) counts).mappingCount());
        for (String op : new String[] {"put-null-key", "put-null-value", "get-null", "contains-null", "merge-null"}) {
            try {
                switch (op) {
                    case "put-null-key" -> counts.put(null, 1);
                    case "put-null-value" -> counts.put("k", null);
                    case "get-null" -> counts.get(null);
                    case "contains-null" -> counts.containsValue(null);
                    default -> counts.merge("k", null, Integer::sum);
                }
                System.out.println(op + ": no exception");
            } catch (NullPointerException e) {
                System.out.println(op + ": NPE");
            }
        }

        // Iterators are weakly consistent: no ConcurrentModificationException.
        Map<Integer, Integer> live = new ConcurrentHashMap<>();
        for (int i = 0; i < 8; i++) {
            live.put(i, i * i);
        }
        int seen = 0;
        for (Iterator<Map.Entry<Integer, Integer>> it = live.entrySet().iterator(); it.hasNext();) {
            Map.Entry<Integer, Integer> e = it.next();
            if (e.getKey() % 2 == 0) {
                it.remove();
            } else {
                e.setValue(-e.getValue());
            }
            seen++;
        }
        System.out.println(seen + " " + live.get(1) + " " + live.get(2) + " " + live.size());
        live.put(100, 0);
        live.keySet().removeIf(k -> k >= 100);
        live.values().removeIf(v -> v == -9);
        live.replaceAll((k, v) -> v * 2);
        System.out.println(live);
        List<String> each = new ArrayList<>();
        live.forEach((k, v) -> each.add(k + ":" + v));
        System.out.println(each);
        Set<String> concurrentSet = ConcurrentHashMap.newKeySet();
        System.out.println(concurrentSet.add("b") + " " + concurrentSet.add("a") + " " + concurrentSet.add("b") + " " + concurrentSet + " " + concurrentSet.contains("a") + " " + concurrentSet.remove("a") + " " + concurrentSet.size());
        live.clear();
        System.out.println(live + " " + live.isEmpty());

        // Many threads.
        ConcurrentHashMap<Integer, AtomicInteger> shared = new ConcurrentHashMap<>();
        ConcurrentHashMap<String, Integer> tally = new ConcurrentHashMap<>();
        int threads = 6, per = 3000;
        CountDownLatch done = new CountDownLatch(threads);
        for (int t = 0; t < threads; t++) {
            final int id = t;
            new Thread(() -> {
                for (int i = 0; i < per; i++) {
                    shared.computeIfAbsent(i % 50, k -> new AtomicInteger()).incrementAndGet();
                    tally.merge("total", 1, Integer::sum);
                    tally.merge("thread-" + id, 1, Integer::sum);
                    tally.compute("evens", (k, v) -> v == null ? 1 : v + 1);
                }
                done.countDown();
            }).start();
        }
        done.await();
        int sum = 0;
        for (AtomicInteger a : shared.values()) {
            sum += a.get();
        }
        System.out.println(shared.size() + " " + sum + " " + tally.get("total") + " " + tally.get("evens") + " " + tally.get("thread-3") + " " + tally.size() + " " + new TreeMap<>(tally).firstKey());
    }
}
