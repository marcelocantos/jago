package cases.enummap_put;

import java.util.*;

public class Main {
    enum Day { MON, TUE, WED, THU }

    public static void main(String[] args) {
        EnumMap<Day, String> m = new EnumMap<>(Day.class);
        System.out.println(m.put(Day.WED, "mid") + " " + m.put(Day.MON, "start") + " " + m.put(Day.WED, "again") + " " + m);
        m.put(Day.THU, "end");
        System.out.println(m + " " + m.get(Day.TUE) + " " + m.containsKey(Day.MON) + " " + m.size());
    }
}
