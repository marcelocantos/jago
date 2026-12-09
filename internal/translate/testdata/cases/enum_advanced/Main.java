package cases.enum_advanced;

import java.util.Arrays;
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.HashMap;
import java.util.Map;

public class Main {
    interface Priced {
        int cents();

        default String label() {
            return "$" + cents() / 100 + "." + String.format("%02d", cents() % 100);
        }
    }

    enum Coffee implements Priced {
        ESPRESSO(250, "short"), LATTE(425, "milky"), MOCHA(475, "sweet") {
            @Override
            public String label() {
                return "*" + super.label() + "*";
            }
        };

        private static final Map<String, Coffee> BY_STYLE = new HashMap<>();
        private static int totalCents;

        static {
            for (Coffee c : values()) {
                BY_STYLE.put(c.style, c);
                totalCents += c.cents;
            }
        }

        private final int cents;
        final String style;

        Coffee(int cents, String style) {
            this.cents = cents;
            this.style = style;
        }

        @Override
        public int cents() {
            return cents;
        }

        static Coffee byStyle(String style) {
            return BY_STYLE.get(style);
        }

        Coffee cheaper() {
            return ordinal() == 0 ? this : values()[ordinal() - 1];
        }
    }

    enum State {
        IDLE, RUNNING, DONE;

        State next() {
            return switch (this) {
                case IDLE -> RUNNING;
                case RUNNING -> DONE;
                case DONE -> throw new IllegalStateException("already done");
            };
        }

        boolean terminal() {
            return this == DONE;
        }
    }

    enum Single {
        INSTANCE;

        int counter;

        int bump() {
            return ++counter;
        }
    }

    public static void main(String[] args) {
        for (Coffee c : Coffee.values()) {
            System.out.println(c + " " + c.label() + " " + c.style + " " + c.cheaper() + " " + c.compareTo(Coffee.LATTE) + " " + c.getDeclaringClass().getSimpleName());
        }
        System.out.println(Coffee.byStyle("milky") + " " + Coffee.byStyle("none") + " " + Coffee.totalCents + " " + Coffee.valueOf("MOCHA").cents() + " " + Arrays.toString(Coffee.values()));
        Priced p = Coffee.ESPRESSO;
        System.out.println(p.label() + " " + (p instanceof Coffee) + " " + (p == Coffee.ESPRESSO));
        State s = State.IDLE;
        StringBuilder trail = new StringBuilder();
        while (!s.terminal()) {
            trail.append(s).append("->");
            s = s.next();
        }
        System.out.println(trail + "" + s);
        try {
            s.next();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        Map<State, Integer> counts = new EnumMap<>(State.class);
        counts.put(State.DONE, 3);
        counts.put(State.IDLE, 1);
        counts.merge(State.DONE, 2, Integer::sum);
        System.out.println(counts + " " + counts.containsKey(State.RUNNING) + " " + counts.keySet());
        EnumSet<State> some = EnumSet.of(State.DONE, State.IDLE);
        EnumSet<State> all = EnumSet.allOf(State.class);
        EnumSet<State> none = EnumSet.noneOf(State.class);
        none.add(State.RUNNING);
        System.out.println(some + " " + all + " " + none + " " + some.contains(State.RUNNING) + " " + all.containsAll(some));
        System.out.println(Single.INSTANCE.bump() + Single.INSTANCE.bump() + " " + Single.valueOf("INSTANCE").counter);
        Map<State, String> hm = new HashMap<>();
        hm.put(State.RUNNING, "r");
        System.out.println(hm.get(State.RUNNING) + " " + hm.get(State.DONE) + " " + State.valueOf("DONE").name().toLowerCase() + " " + State.DONE.toString().length() + " " + State.RUNNING.equals(State.RUNNING) + " " + (State.IDLE.hashCode() == State.IDLE.hashCode()));
        switch (s) {
            case IDLE:
            case RUNNING:
                System.out.println("active");
                break;
            case DONE:
                System.out.println("finished");
        }
    }
}
