package cases.r2_col_nav_windows;

import java.util.TreeMap;

/** descendingMap, navigableKeySet, headSet and tailSet write through. */
public class Main {
    public static void main(String[] args) {
        TreeMap<Integer, String> m = new TreeMap<>();
        m.put(1, "a");
        m.put(2, "b");
        m.put(3, "c");
        m.put(4, "d");
        var desc = m.descendingMap();
        System.out.println("desc " + desc);
        desc.put(5, "e");
        System.out.println("put-desc " + m);
        desc.remove(1);
        System.out.println("rm-desc " + m);
        var keys = m.navigableKeySet();
        System.out.println("nav " + keys);
        keys.remove(2);
        System.out.println("rm-nav " + m);
        var head = m.headMap(4, false);
        var tail = m.tailMap(4, true);
        System.out.println("head " + head + " tail " + tail);
        head.put(0, "z");
        tail.put(6, "f");
        System.out.println("windows " + m);
        var hs = keys.headSet(5, false);
        System.out.println("headset " + hs);
        hs.clear();
        System.out.println("cleared " + m);
    }
}
