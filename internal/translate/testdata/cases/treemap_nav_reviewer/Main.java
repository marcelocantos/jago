package cases.treemap_nav_reviewer;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        TreeMap<Integer, String> tm = new TreeMap<>();
        tm.put(30, "thirty");
        tm.put(10, "ten");
        tm.put(50, "fifty");
        tm.put(20, "twenty");
        tm.put(40, "forty");
        System.out.println("tm=" + tm);
        System.out.println("first=" + tm.firstKey() + " last=" + tm.lastKey());
        System.out.println("floor(25)=" + tm.floorKey(25) + " floor(20)=" + tm.floorKey(20) + " floor(5)=" + tm.floorKey(5));
        System.out.println("ceil(25)=" + tm.ceilingKey(25) + " ceil(20)=" + tm.ceilingKey(20) + " ceil(55)=" + tm.ceilingKey(55));
        System.out.println("lower(20)=" + tm.lowerKey(20) + " higher(20)=" + tm.higherKey(20));
        System.out.println("desc=" + tm.descendingMap());
        System.out.println("sub(20,true,40,true)=" + tm.subMap(20, true, 40, true));
        System.out.println("head(30)=" + tm.headMap(30) + " tail(30)=" + tm.tailMap(30));

        // Mutate through subMap view (tests whether view is live or copy!)
        NavigableMap<Integer, String> sub = tm.subMap(20, true, 40, true);
        sub.put(25, "twenty-five");
        System.out.println("after sub.put(25): tm=" + tm);

        // Natural order null key throws NPE
        try {
            tm.put(null, "nope");
        } catch (NullPointerException e) {
            System.out.println("nat-null: " + e.getClass().getSimpleName());
        }

        // Custom comparator accepting null keys!
        TreeMap<String, Integer> nullOk = new TreeMap<>(Comparator.nullsFirst(Comparator.naturalOrder()));
        nullOk.put("b", 2);
        nullOk.put(null, 0);
        nullOk.put("a", 1);
        System.out.println("nullOk=" + nullOk + " get(null)=" + nullOk.get(null) + " firstKey=" + nullOk.firstKey());

        // pollFirstEntry / pollLastEntry
        System.out.println("pollFirst=" + tm.pollFirstEntry() + " pollLast=" + tm.pollLastEntry() + " rem=" + tm);
    }
}
