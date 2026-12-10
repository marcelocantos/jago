package cases.ternary_boxing;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class Main {
    static Integer nothing() {
        return null;
    }

    static Object pick(boolean b) {
        return b ? 1 : "one";
    }

    static Object numeric(boolean b) {
        return b ? 1 : 2.0;
    }

    static Object boxedMix(boolean b) {
        Integer i = 7;
        Long l = 8L;
        return b ? i : l;
    }

    public static void main(String[] args) {
        System.out.println(pick(true) + " " + pick(false) + " " + numeric(true) + " " + numeric(false) + " " + boxedMix(true) + " " + boxedMix(false) + " " + numeric(true).getClass().getSimpleName() + " " + boxedMix(true).getClass().getSimpleName());
        boolean flag = args.length == 0;
        Integer maybe = flag ? nothing() : Integer.valueOf(1);
        System.out.println(maybe);
        try {
            int forced = flag ? nothing() : 1;
            System.out.println(forced);
        } catch (NullPointerException e) {
            System.out.println("unboxing null in a conditional");
        }
        char c = flag ? 'x' : 0;
        int widened = flag ? 'x' : 1000;
        Object ch = flag ? 'x' : 0;
        Object notChar = flag ? 'x' : args.length;
        long big = flag ? 1 : 2L;
        System.out.println(c + " " + widened + " " + ch + " " + notChar + " " + big + " " + (flag ? null : 0) + " " + (flag ? "s" : null) + " " + (!flag ? 1 : flag ? 2 : 3));

        Integer a = 127, b = 127, x = 128, y = 128;
        Long la = 127L, lb = 127L, lx = 128L, ly = 128L;
        System.out.println((a == b) + " " + (x == y) + " " + x.equals(y) + " " + (la == lb) + " " + (lx == ly) + " " + (x == 128) + " " + (a <= b) + " " + (x >= y) + " " + la.equals(127) + " " + la.equals(127L) + " " + new Object().equals(null) + " " + Integer.valueOf(1000).equals(1000) + " " + (Integer.valueOf(5) == Integer.valueOf(5)) + " " + (Boolean.TRUE == Boolean.valueOf(true)) + " " + (Character.valueOf('a') == Character.valueOf('a')) + " " + ((Object) 'a' == (Object) 'a'));

        Integer counter = 0;
        counter++;
        counter += 5;
        counter = counter * 2;
        Integer copy = counter;
        counter--;
        Double d = 1.5;
        d *= 2;
        Character letter = 'a';
        letter++;
        Boolean on = true;
        on &= false;
        Long total = 0L;
        for (int i = 0; i < 5; i++) {
            total += i;
        }
        Short sh = 10;
        Byte by = 20;
        System.out.println(counter + " " + copy + " " + d + " " + letter + " " + on + " " + total + " " + (sh + by) + " " + (sh < by) + " " + sh.equals((short) 10) + " " + (byte) (by + 120));

        List<Integer> list = new ArrayList<>(List.of(10, 20, 30, 1, 2));
        list.remove(1);
        list.remove(Integer.valueOf(1));
        list.remove((Object) 30);
        int first = list.get(0);
        long sum = 0;
        for (int v : list) {
            sum += v;
        }
        Map<Character, Integer> freq = new HashMap<>();
        for (char ch2 : "hello".toCharArray()) {
            freq.put(ch2, freq.getOrDefault(ch2, 0) + 1);
        }
        int ls = freq.get('l');
        Integer missing = freq.get('z');
        System.out.println(list + " " + first + " " + sum + " " + freq + " " + ls + " " + missing + " " + list.contains(2) + " " + list.indexOf(2) + " " + list.contains(2L));
        try {
            int boom = freq.get('z');
            System.out.println(boom);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        Object o = 42;
        Object l = 42L;
        Object s = (short) 42;
        System.out.println(o.equals(l) + " " + o.equals(42) + " " + l.equals(42L) + " " + s.equals(o) + " " + o.hashCode() + " " + l.hashCode() + " " + ((Integer) o + (Long) l) + " " + (o instanceof Number) + " " + (o instanceof Comparable) + " " + Double.valueOf(0.0).equals(-0.0) + " " + (0.0 == -0.0) + " " + Double.valueOf(Double.NaN).equals(Double.NaN) + " " + Float.valueOf(1f).equals(1.0));
    }
}
