package cases.adv_enum_corners;

// Enums: constant-specific bodies (a subclass whose getClass differs from
// getDeclaringClass), values() a fresh array each time, valueOf failures,
// switch on an enum with a default, ordinal and compareTo, an enum's
// static field initialised after its constants.
public class Main {
    enum Op {
        ADD { int apply(int a, int b) { return a + b; } },
        MUL { int apply(int a, int b) { return a * b; } };
        static int created;
        Op() { }
        abstract int apply(int a, int b);
    }
    enum Color { RED, GREEN, BLUE }

    public static void main(String[] args) {
        System.out.println(Op.ADD.apply(2, 3) + " " + Op.MUL.apply(2, 3));
        System.out.println(Op.ADD.getDeclaringClass().getSimpleName() + " " + (Op.ADD.getClass() == Op.class));
        Color[] v = Color.values();
        v[0] = null;
        System.out.println(Color.values()[0] + " " + (Color.values() != Color.values()));
        try { Color.valueOf("red"); } catch (IllegalArgumentException e) { System.out.println(e.getMessage()); }
        try { Color.valueOf(null); } catch (NullPointerException e) { System.out.println("NPE " + e.getMessage()); }
        System.out.println(Color.BLUE.ordinal() + " " + Color.RED.compareTo(Color.BLUE) + " " + Color.GREEN.name());
        for (Color c : Color.values()) {
            switch (c) {
                case RED -> System.out.print("r");
                default -> System.out.print("x");
            }
        }
        System.out.println();
    }
}
