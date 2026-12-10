package cases.class_literals;

import java.util.ArrayList;
import java.util.List;

/** Every modelled member of Class, on class literals of every shape and on getClass() of values. */
public class Main {
    interface Shape { }
    enum Color { RED, GREEN { @Override public String toString() { return "g"; } } }
    record Point(int x, int y) { }
    static class Base { }
    static class Derived extends Base implements Shape { }

    static String describe(Class<?> c) {
        String sup = c.getSuperclass() == null ? "null" : c.getSuperclass().getName();
        return c.getName() + " | " + c.getSimpleName() + " | " + c.getTypeName() + " | " + c.getCanonicalName()
            + " | arr=" + c.isArray() + " prim=" + c.isPrimitive() + " iface=" + c.isInterface()
            + " enum=" + c.isEnum() + " rec=" + c.isRecord() + " | " + c + " | super=" + sup;
    }

    static String inst(Class<?> c, Object o) {
        try {
            Object r = c.cast(o);
            return c.isInstance(o) + "/" + (r == null ? "null" : "ok");
        } catch (ClassCastException e) {
            return c.isInstance(o) + "/CCE:" + e.getMessage();
        }
    }

    public static void main(String[] args) {
        class Local { }
        Object anon = new Object() { };
        List<Class<?>> all = new ArrayList<>();
        all.add(String[].class);
        all.add(int[].class);
        all.add(long[][].class);
        all.add(String[][].class);
        all.add(Object[].class);
        all.add(Main[].class);
        all.add(Point[].class);
        all.add(Color[].class);
        all.add(Shape[].class);
        all.add(Local[].class);
        all.add(int.class);
        all.add(boolean.class);
        all.add(void.class);
        all.add(String.class);
        all.add(Integer.class);
        all.add(Main.class);
        all.add(Shape.class);
        all.add(Color.class);
        all.add(Point.class);
        all.add(Derived.class);
        all.add(Local.class);
        all.add(anon.getClass());
        all.add(Color.GREEN.getClass());
        for (Class<?> c : all) {
            System.out.println(describe(c));
        }
        String[] s = {"a"};
        int[] ints = {1};
        Object[] objs = {"x"};
        Derived[] ds = {new Derived()};
        System.out.println("getClass " + (s.getClass() == String[].class) + " " + (ints.getClass() == int[].class)
            + " " + (objs.getClass() == Object[].class) + " " + (ds.getClass() == Derived[].class)
            + " " + (new int[2][3].getClass() == int[][].class));
        System.out.println(describe(new Point[0].getClass()));
        System.out.println("inst String[] " + inst(String[].class, s) + " " + inst(String[].class, objs) + " " + inst(String[].class, "a") + " " + inst(String[].class, null));
        System.out.println("inst Object[] " + inst(Object[].class, s) + " " + inst(Object[].class, ds) + " " + inst(Object[].class, ints) + " " + inst(Object[].class, objs));
        System.out.println("inst Base[] " + inst(Base[].class, ds) + " " + inst(Derived[].class, ds) + " " + inst(Base[].class, objs));
        System.out.println("inst int[] " + inst(int[].class, ints) + " " + inst(int[].class, s) + " " + inst(long[].class, ints));
        System.out.println("inst Object " + inst(Object.class, s) + " " + inst(Object.class, ints) + " " + inst(Base.class, new Derived()) + " " + inst(Derived.class, new Base()));
        System.out.println("inst String " + inst(String.class, "x") + " " + inst(String.class, 3) + " " + inst(Integer.class, 3) + " " + inst(Integer.class, 3L));
        System.out.println("enum " + Color.RED.getClass().isEnum() + " " + Color.GREEN.getClass().isEnum() + " " + Color.GREEN.getDeclaringClass().getSimpleName());
        Class raw = Color.class;
        Object[] ec = raw.getEnumConstants();
        Class rawMain = Main.class;
        System.out.println("enum constants " + ec.length + " " + ec[1] + " " + (rawMain.getEnumConstants() == null));
    }
}
