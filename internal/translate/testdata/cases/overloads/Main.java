package cases.overloads;

import java.util.List;

public class Main {
    static String f(int x) {
        return "int";
    }

    static String f(long x) {
        return "long";
    }

    static String f(double x) {
        return "double";
    }

    static String f(Integer x) {
        return "Integer";
    }

    static String f(Object x) {
        return "Object";
    }

    static String f(String x) {
        return "String";
    }

    static String f(int... xs) {
        return "int...";
    }

    static String f(char x) {
        return "char";
    }

    static String g(Object a, String b) {
        return "Object,String";
    }

    static String g(String a, Object b) {
        return "String,Object";
    }

    static String h(List<String> l) {
        return "List";
    }

    static String h(Iterable<String> l) {
        return "Iterable";
    }

    static class Printer {
        String print(Object o) {
            return "obj:" + o;
        }

        String print(String s) {
            return "str:" + s;
        }

        String print(int i) {
            return "int:" + i;
        }

        String print(int i, int j) {
            return "ints:" + (i + j);
        }
    }

    static class Fancy extends Printer {
        @Override
        String print(String s) {
            return "fancy:" + s;
        }

        String print(double d) {
            return "dbl:" + d;
        }
    }

    Main() {
        this(1);
        System.out.println("Main()");
    }

    Main(int x) {
        this("s" + x);
        System.out.println("Main(int)");
    }

    Main(String s) {
        System.out.println("Main(String " + s + ")");
    }

    public static void main(String[] args) {
        byte b = 1;
        short s = 2;
        char c = 'c';
        long l = 4;
        float fl = 5f;
        Integer boxed = 6;
        Object o = "seven";
        System.out.println(f(1) + " " + f(b) + " " + f(s) + " " + f(c) + " " + f(l) + " " + f(fl) + " " + f(boxed) + " " + f(o) + " " + f("str") + " " + f() + " " + f(1, 2) + " " + f((Object) 1) + " " + f(2.0) + " " + f((Integer) null) + " " + f(new int[0]));
        System.out.println(g("a", (Object) "b") + " " + g((Object) "a", "b") + " " + h(List.of("x")) + " " + h((Iterable<String>) List.of("x")));
        Printer p = new Fancy();
        Fancy fz = new Fancy();
        System.out.println(p.print("x") + " " + p.print((Object) "x") + " " + p.print(3) + " " + p.print(3, 4) + " " + p.print('c') + " " + fz.print(3.5) + " " + fz.print(3) + " " + fz.print(3L) + " " + p.print(3L) + " " + p.print(null == null ? "n" : o));
        new Main();
    }
}
