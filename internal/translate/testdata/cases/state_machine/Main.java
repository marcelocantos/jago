package cases.state_machine;

import java.util.ArrayList;
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.function.Predicate;

public class Main {
    enum State {
        NEW, PAID, SHIPPED, DELIVERED, CANCELLED;

        boolean isFinal() {
            return this == DELIVERED || this == CANCELLED;
        }
    }

    enum Event {
        PAY("payment"), SHIP("shipment"), DELIVER("delivery"), CANCEL("cancellation"), REFUND("refund");

        final String noun;

        Event(String noun) {
            this.noun = noun;
        }
    }

    static class IllegalTransition extends RuntimeException {
        IllegalTransition(State from, Event event) {
            super("no " + event.noun + " in state " + from);
        }
    }

    record Transition(State from, Event event, State to, Predicate<Order> guard) {
    }

    static class Order {
        final String id;
        final int amount;
        State state = State.NEW;
        final List<String> history = new ArrayList<>();
        int refunds;

        Order(String id, int amount) {
            this.id = id;
            this.amount = amount;
        }
    }

    static class Machine {
        private final Map<State, Map<Event, Transition>> table = new EnumMap<>(State.class);
        private final List<String> audit = new ArrayList<>();

        Machine on(State from, Event event, State to) {
            return on(from, event, to, o -> true);
        }

        Machine on(State from, Event event, State to, Predicate<Order> guard) {
            table.computeIfAbsent(from, k -> new EnumMap<>(Event.class)).put(event, new Transition(from, event, to, guard));
            return this;
        }

        Optional<Transition> find(State from, Event event) {
            return Optional.ofNullable(table.get(from)).map(m -> m.get(event));
        }

        State fire(Order order, Event event) {
            Transition t = find(order.state, event).orElseThrow(() -> new IllegalTransition(order.state, event));
            if (!t.guard().test(order)) {
                audit.add(order.id + ": " + event + " refused");
                return order.state;
            }
            order.history.add(order.state + "->" + t.to());
            order.state = t.to();
            if (event == Event.REFUND) {
                order.refunds++;
            }
            audit.add(order.id + ": " + event + " ok");
            return order.state;
        }

        EnumSet<Event> allowed(State s) {
            EnumSet<Event> out = EnumSet.noneOf(Event.class);
            Map<Event, Transition> row = table.get(s);
            if (row != null) {
                out.addAll(row.keySet());
            }
            return out;
        }
    }

    public static void main(String[] args) {
        Machine machine = new Machine()
                .on(State.NEW, Event.PAY, State.PAID, o -> o.amount > 0)
                .on(State.NEW, Event.CANCEL, State.CANCELLED)
                .on(State.PAID, Event.SHIP, State.SHIPPED)
                .on(State.PAID, Event.CANCEL, State.CANCELLED)
                .on(State.PAID, Event.REFUND, State.NEW, o -> o.refunds < 1)
                .on(State.SHIPPED, Event.DELIVER, State.DELIVERED);
        Map<String, Order> orders = new LinkedHashMap<>();
        for (String spec : new String[] {"a:10", "b:0", "c:25", "d:5"}) {
            String[] parts = spec.split(":");
            orders.put(parts[0], new Order(parts[0], Integer.parseInt(parts[1])));
        }
        Event[][] scripts = {
            {Event.PAY, Event.SHIP, Event.DELIVER, Event.CANCEL},
            {Event.PAY, Event.CANCEL},
            {Event.PAY, Event.REFUND, Event.PAY, Event.REFUND, Event.SHIP},
            {Event.SHIP},
        };
        int i = 0;
        for (Order order : orders.values()) {
            for (Event e : scripts[i++]) {
                try {
                    State s = machine.fire(order, e);
                    if (s.isFinal()) {
                        order.history.add("final:" + s.name().toLowerCase());
                    }
                } catch (IllegalTransition ex) {
                    order.history.add("!" + ex.getMessage());
                }
            }
            System.out.println(order.id + " " + order.state + " " + order.history + " refunds=" + order.refunds);
        }
        System.out.println(machine.audit);
        for (State s : State.values()) {
            System.out.print(s + "=" + machine.allowed(s) + " ");
        }
        System.out.println();
        Map<State, Integer> tally = new EnumMap<>(State.class);
        Map<Boolean, List<String>> byFinal = new LinkedHashMap<>();
        for (Order o : orders.values()) {
            tally.merge(o.state, 1, Integer::sum);
            byFinal.computeIfAbsent(o.state.isFinal(), k -> new ArrayList<>()).add(o.id);
        }
        EnumSet<State> unused = EnumSet.complementOf(EnumSet.copyOf(tally.keySet()));
        System.out.println(tally + " " + byFinal + " " + unused + " " + EnumSet.range(State.PAID, State.DELIVERED) + " " + EnumSet.allOf(Event.class).size() + " " + machine.find(State.DELIVERED, Event.PAY).isPresent() + " " + machine.find(State.PAID, Event.SHIP).map(Transition::to).orElse(null) + " " + State.valueOf("PAID").compareTo(State.SHIPPED) + " " + Event.valueOf("REFUND").noun);
        try {
            State.valueOf("UNKNOWN");
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
    }
}
