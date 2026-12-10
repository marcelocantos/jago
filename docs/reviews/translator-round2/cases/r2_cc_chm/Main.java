package cases.r2_cc_chm;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.ConcurrentHashMap;

/** compute and computeIfAbsent, then a sorted view of the map. No nested update of the same key. */
public class Main {
    public static void main(String[] args) {
        ConcurrentHashMap<String, Integer> m = new ConcurrentHashMap<>();
        m.put("b", 1);
        m.compute("b", (k, v) -> v + 1);
        m.computeIfAbsent("a", k -> k.length());
        m.compute("missing", (k, v) -> v);
        List<String> keys = new ArrayList<>(m.keySet());
        Collections.sort(keys);
        StringBuilder sb = new StringBuilder();
        for (String k : keys) {
            sb.append(k).append('=').append(m.get(k)).append(' ');
        }
        System.out.println(sb.toString());
        var it = m.entrySet().iterator();
        int guard = 0;
        while (it.hasNext() && guard < 8) {
            var e = it.next();
            if (e.getKey().length() == 1) {
                m.put(e.getKey() + "x", 0);
            }
            guard++;
        }
        keys = new ArrayList<>(m.keySet());
        Collections.sort(keys);
        System.out.println(keys + " guard=" + guard);
    }
}
