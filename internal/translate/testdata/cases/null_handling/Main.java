package cases.null_handling;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;

public class Main {
    static class Person {
        String name;
        Person boss;
        List<String> tags;

        Person(String name, Person boss) {
            this.name = name;
            this.boss = boss;
        }

        String bossName() {
            return boss == null ? "nobody" : boss.name;
        }
    }

    static String describe(Object o) {
        if (o == null) {
            return "null!";
        }
        return o.getClass().getSimpleName() + ":" + o;
    }

    static int len(String s) {
        return s == null ? -1 : s.length();
    }

    public static void main(String[] args) {
        Person top = new Person("top", null);
        Person mid = new Person(null, top);
        System.out.println(top.bossName() + " " + mid.bossName() + " " + mid.name + " " + (mid.name == null) + " " + (top.tags == null) + " " + describe(null) + " " + describe(mid.name) + " " + describe("x") + " " + len(null) + len(""));
        String s = null;
        String t = "t";
        System.out.println(s + t + " " + t + s + " " + (s == null ? t : s) + " " + Objects.equals(s, null) + " " + Objects.equals(s, t) + " " + Objects.hash(s, t, 1) + " " + Objects.hashCode(s) + " " + Objects.toString(s) + " " + Objects.isNull(s) + " " + Objects.nonNull(t) + " " + String.valueOf((Object) null) + " " + t.equals(s) + " " + "null".equals(s + ""));
        List<String> list = new ArrayList<>();
        list.add(null);
        list.add("a");
        list.add(null);
        System.out.println(list + " " + list.contains(null) + " " + list.indexOf(null) + " " + list.lastIndexOf(null) + " " + list.remove(null) + " " + list + " " + list.get(1));
        Map<String, String> map = new HashMap<>();
        map.put(null, "nullkey");
        map.put("k", null);
        System.out.println(map + " " + map.get(null) + " " + map.get("k") + " " + map.containsKey("k") + " " + map.containsKey("zz") + " " + map.getOrDefault("k", "def") + " " + map.getOrDefault("zz", "def") + " " + map.putIfAbsent("k", "now") + " " + map.get("k") + " " + map.containsValue(null));
        Integer boxed = null;
        Object obj = boxed;
        Boolean flag = null;
        System.out.println(obj + " " + (boxed == null) + " " + (flag == null) + " " + (obj instanceof Integer) + " " + Optional.ofNullable(boxed).map(x -> x + 1).orElse(-1) + " " + Optional.ofNullable(t).map(String::length).orElse(-1));
        String[] arr = new String[2];
        Object[] objs = {null, "x"};
        System.out.println(arr[0] + arr[1] + " " + objs[0] + " " + (arr[0] == null) + " " + (objs[0] == null) + " " + String.join(",", "a", null, "b") + " " + List.of("a").contains("b"));
        StringBuilder sb = new StringBuilder();
        sb.append(s).append((Object) null).append(boxed).append(flag);
        System.out.println(sb + " " + sb.length());
        Person none = null;
        try {
            System.out.println(none.name);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println(mid.boss.boss.name);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println(top.tags.size());
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println(mid.name.length());
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            int x = (Integer) obj;
            System.out.println(x);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            Objects.requireNonNull(s, "s is required");
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        System.out.println((String) null + (Object) null + (Integer) null);
    }
}
