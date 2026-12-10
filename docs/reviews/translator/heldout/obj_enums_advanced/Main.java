package cases.obj_enums_advanced;

import java.util.*;

public class Main {
    enum Op {
        ADD("+") {
            @Override int apply(int a, int b) { return a + b; }
            @Override String desc() { return "plus:" + super.desc(); }
        },
        SUB("-") {
            @Override int apply(int a, int b) { return a - b; }
        },
        MUL("*") {
            @Override int apply(int a, int b) { return a * b; }
        };

        final String sym;
        Op(String sym) { this.sym = sym; }
        abstract int apply(int a, int b);
        String desc() { return sym + "(" + ordinal() + ")"; }
    }

    static String switchWithDefault(Op op) {
        return switch (op) {
            case ADD -> "add";
            case SUB -> "sub";
            default -> "other:" + op.name();
        };
    }

    static String switchExhaustive(Op op) {
        return switch (op) {
            case ADD -> "A";
            case SUB -> "S";
            case MUL -> "M";
        };
    }

    public static void main(String[] args) {
        for (Op op : Op.values()) {
            System.out.println(op.name() + " ord=" + op.ordinal() + " apply=" + op.apply(6, 3) + " desc=" + op.desc()
                + " swD=" + switchWithDefault(op) + " swE=" + switchExhaustive(op));
        }
        System.out.println("cmp: " + Op.ADD.compareTo(Op.MUL) + " " + Op.MUL.compareTo(Op.ADD) + " " + Op.SUB.compareTo(Op.SUB));
        System.out.println("valueOf: " + Op.valueOf("SUB"));
        try {
            Op.valueOf("DIV");
        } catch (IllegalArgumentException e) {
            System.out.println("valueOf fail: " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }
        try {
            Op nullOp = null;
            switchExhaustive(nullOp);
        } catch (NullPointerException e) {
            System.out.println("null switch: " + e.getClass().getSimpleName());
        }

        // EnumMap and EnumSet order (always declaration order)
        EnumMap<Op, String> em = new EnumMap<>(Op.class);
        em.put(Op.MUL, "m");
        em.put(Op.ADD, "a");
        em.put(Op.SUB, "s");
        System.out.println("EnumMap: " + em);

        EnumSet<Op> es1 = EnumSet.of(Op.MUL, Op.ADD);
        EnumSet<Op> es2 = EnumSet.complementOf(es1);
        EnumSet<Op> es3 = EnumSet.range(Op.ADD, Op.SUB);
        System.out.println("EnumSet: " + es1 + " comp=" + es2 + " range=" + es3 + " all=" + EnumSet.allOf(Op.class) + " none=" + EnumSet.noneOf(Op.class));
    }
}
