package cases.static_init;

public class Main {
    static StringBuilder log = new StringBuilder();

    static String note(String s) {
        log.append(s).append(';');
        return s;
    }

    static class A {
        static final String CONST = "const";
        static String first = note("A.first");
        static int counter;

        static {
            note("A.static-block");
            counter = B.value + 1;
        }

        static String second = note("A.second");

        String inst = note("A.inst-field");

        {
            note("A.inst-block");
        }

        A() {
            note("A.ctor");
        }

        static void touch() {
            note("A.touch");
        }
    }

    static class B {
        static int value = init();

        static int init() {
            note("B.init sees A.counter=" + A.counter);
            return 41;
        }
    }

    static class Parent {
        static String p = note("Parent.static");
        String pf = note("Parent.field");

        Parent() {
            note("Parent.ctor");
        }
    }

    static class Child extends Parent {
        static String c = note("Child.static");
        String cf = note("Child.field");

        Child() {
            super();
            note("Child.ctor");
        }
    }

    static class Lazy {
        static {
            note("Lazy.init");
        }

        static final int COMPILE_TIME = 5;
        static final Integer RUN_TIME = 6;
    }

    static class Failing {
        static int bad = Integer.parseInt("not a number");

        static void use() {
        }
    }

    public static void main(String[] args) {
        note("main.start");
        System.out.println(A.CONST);
        note("after const");
        A.touch();
        System.out.println(A.counter);
        new A();
        new A();
        new Child();
        new Child();
        System.out.println(Lazy.COMPILE_TIME);
        note("after compile-time constant");
        System.out.println(Lazy.RUN_TIME);
        for (String entry : log.toString().split(";")) {
            System.out.println(entry);
        }
        try {
            Failing.use();
        } catch (ExceptionInInitializerError e) {
            System.out.println("init failed: " + e.getCause());
        }
        try {
            Failing.use();
        } catch (NoClassDefFoundError e) {
            System.out.println(e.getMessage());
        }
    }
}
