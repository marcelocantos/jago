package cases.dec_d12_chm_edge;

import java.util.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) {
        // Table sizing, growth, split order with colliding strings & integers
        ConcurrentHashMap<String, Integer> m1 = new ConcurrentHashMap<>();
        String[] keys = {"Aa", "BB", "AaAa", "BBBB", "AaBB", "BBAa", "k1", "k2", "k3", "k4", "k5", "k6", "k7", "k8", "k9", "k10", "k11", "k12", "k13"};
        for (int i = 0; i < keys.length; i++) m1.put(keys[i], i);
        System.out.println("m1=" + new ArrayList<>(m1.keySet()));

        // Copy constructor vs putAll with different initial capacities
        ConcurrentHashMap<String, Integer> m2 = new ConcurrentHashMap<>(m1);
        System.out.println("copy=" + new ArrayList<>(m2.keySet()));

        ConcurrentHashMap<String, Integer> m3 = new ConcurrentHashMap<>(4);
        m3.putAll(m1);
        System.out.println("cap4+putAll=" + new ArrayList<>(m3.keySet()));

        ConcurrentHashMap<Integer, Integer> mi = new ConcurrentHashMap<>(8);
        for (int i = 0; i < 40; i++) mi.put(i * 17, i);
        System.out.println("ints=" + new ArrayList<>(mi.keySet()));

        // compute removing key, merge returning null removing key, replace
        m1.compute("k1", (k, v) -> null);
        m1.merge("k2", 100, (o, n) -> null);
        m1.merge("k3", 100, Integer::sum);
        System.out.println("after mut: hasK1=" + m1.containsKey("k1") + " hasK2=" + m1.containsKey("k2") + " k3=" + m1.get("k3"));
    }
}
