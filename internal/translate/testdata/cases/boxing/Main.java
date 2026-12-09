package cases.boxing;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class Main {
    static Integer maybe(boolean b) {
        return b ? 7 : null;
    }

    static int unbox(Integer x) {
        return x;
    }

    static long widen(Integer x) {
        return x;
    }

    static Object box(int x) {
        return x;
    }

    public static void main(String[] args) {
        Integer a = 127, b = 127;
        System.out.println(a == b);
        Integer c = 128, d = 128;
        System.out.println(c == d);
        System.out.println(c.equals(d));
        Long l1 = 127L, l2 = 127L;
        System.out.println(l1 == l2);
        Long l3 = 1000L, l4 = 1000L;
        System.out.println(l3 == l4);
        System.out.println(l3.equals(1000));
        System.out.println(l3.equals(1000L));
        Integer n = new Integer(5);
        Integer m = new Integer(5);
        System.out.println(n == m);
        System.out.println(n.equals(m));
        System.out.println(Integer.valueOf(5) == Integer.valueOf(5));
        Boolean t1 = true, t2 = Boolean.TRUE;
        System.out.println(t1 == t2);
        Character ch1 = 'a', ch2 = 'a';
        System.out.println(ch1 == ch2);
        Double d1 = 1.0, d2 = 1.0;
        System.out.println(d1 == d2);
        System.out.println(d1.equals(d2));
        Double nan = Double.NaN;
        System.out.println(nan.equals(Double.NaN));
        System.out.println(Double.NaN == Double.NaN);
        Double pz = 0.0, nz = -0.0;
        System.out.println(pz.equals(nz));
        System.out.println(0.0 == -0.0);
        int sum = a + c;
        System.out.println(sum);
        Integer inc = 10;
        inc++;
        inc += 5;
        System.out.println(inc);
        System.out.println(unbox(maybe(true)));
        try {
            System.out.println(unbox(maybe(false)));
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            Integer nothing = null;
            int x = nothing;
            System.out.println(x);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            Map<String, Integer> counts = new HashMap<>();
            int missing = counts.get("nope");
            System.out.println(missing);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            Boolean flag = null;
            if (flag) {
                System.out.println("yes");
            }
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(widen(3));
        Object o = box(42);
        System.out.println(o instanceof Integer);
        System.out.println(o instanceof Long);
        System.out.println(o.getClass().getName());
        System.out.println((Integer) o + 1);
        Object lo = 42L;
        System.out.println(lo.equals(o));
        System.out.println(o.hashCode() + " " + lo.hashCode());
        Object ch = 'x';
        System.out.println(ch.getClass().getSimpleName() + " " + ch);
        Object dbl = 1.5;
        Object flt = 1.5f;
        System.out.println(dbl.equals(flt));
        System.out.println(((Number) dbl).intValue());
        List<Integer> list = new ArrayList<>();
        list.add(1);
        list.add(2);
        list.add(300);
        list.remove(Integer.valueOf(1));
        list.remove(0);
        System.out.println(list);
        int total = 0;
        for (int v : list) {
            total += v;
        }
        System.out.println(total);
        long big = list.get(0);
        double asDouble = list.get(0);
        System.out.println(big + " " + asDouble);
        Integer ternary = total > 0 ? list.get(0) : Integer.valueOf(0);
        System.out.println(ternary);
        System.out.println(true ? 1 : 2.0);
        System.out.println(true ? (Object) 1 : "s");
        Integer nul = null;
        try {
            int r = total > 0 ? nul : 0;
            System.out.println(r);
        } catch (NullPointerException e) {
            System.out.println("NPE in conditional");
        }
        System.out.println(Integer.parseInt("-42") + Integer.valueOf("8"));
        System.out.println(Long.parseLong("9000000000"));
        System.out.println(Double.parseDouble("1e3"));
        System.out.println(Boolean.parseBoolean("TRUE"));
        try {
            Integer.parseInt("12x");
        } catch (NumberFormatException e) {
            System.out.println(e.getMessage());
        }
        try {
            Integer.parseInt("");
        } catch (NumberFormatException e) {
            System.out.println(e.getMessage());
        }
        try {
            Integer.parseInt("99999999999");
        } catch (NumberFormatException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(Integer.toString(255, 16) + " " + Integer.toHexString(-1) + " " + Integer.toBinaryString(5));
        System.out.println(Integer.MAX_VALUE + " " + Integer.compare(3, 5) + " " + Integer.max(3, 5));
        System.out.println(Character.isLetter('x') + " " + Character.toUpperCase('x') + " " + Character.getNumericValue('7'));
        System.out.println(Double.compare(0.0, -0.0) + " " + Double.isNaN(0.0 / 0));
        byte by = 10;
        Byte boxedByte = by;
        Short boxedShort = (short) 3;
        System.out.println(boxedByte + boxedShort);
        char cc = 65;
        Character boxedChar = cc;
        System.out.println(boxedChar);
        System.out.println(boxedChar + 1);
    }
}
