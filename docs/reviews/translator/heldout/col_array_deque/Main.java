package cases.col_array_deque;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        ArrayDeque<String> dq = new ArrayDeque<>();
        dq.addLast("b");
        dq.addFirst("a");
        dq.offerLast("c");
        dq.offerFirst("z");
        dq.addLast("b");
        System.out.println("dq=" + dq + " first=" + dq.peekFirst() + " last=" + dq.peekLast());

        // descendingIterator
        List<String> desc = new ArrayList<>();
        Iterator<String> dit = dq.descendingIterator();
        while (dit.hasNext()) desc.add(dit.next());
        System.out.println("desc=" + desc);

        System.out.println("remFirst(b)=" + dq.removeFirstOccurrence("b") + " dq=" + dq);
        dq.addFirst("b");
        System.out.println("remLast(b)=" + dq.removeLastOccurrence("b") + " dq=" + dq);

        // Stack ops: push / pop
        dq.push("TOP");
        System.out.println("pop=" + dq.pop() + " pollFirst=" + dq.pollFirst() + " pollLast=" + dq.pollLast());

        // Null NPE
        try {
            dq.addLast(null);
        } catch (NullPointerException e) {
            System.out.println("null NPE: " + e.getClass().getSimpleName());
        }

        // Empty exceptions
        dq.clear();
        System.out.println("empty poll=" + dq.pollFirst() + " peek=" + dq.peekFirst());
        try {
            dq.pop();
        } catch (NoSuchElementException e) {
            System.out.println("empty pop: " + e.getClass().getSimpleName());
        }
        try {
            dq.removeFirst();
        } catch (NoSuchElementException e) {
            System.out.println("empty removeFirst: " + e.getClass().getSimpleName());
        }
    }
}
