package cases.deques;

import java.util.ArrayDeque;
import java.util.Deque;
import java.util.Iterator;
import java.util.LinkedList;
import java.util.NoSuchElementException;
import java.util.Queue;

public class Main {
    static void drive(String name, Deque<String> d) {
        d.push("b");
        d.push("a");
        d.addLast("c");
        d.offer("d");
        d.offerFirst("z");
        d.add("e");
        StringBuilder sb = new StringBuilder(name + ": " + d + " " + d.size() + " " + d.peek() + d.peekFirst() + d.peekLast() + d.getFirst() + d.getLast() + d.element() + " ");
        sb.append(d.pop()).append(d.poll()).append(d.pollLast()).append(d.removeFirst()).append(d.removeLast()).append(d.remove()).append(' ').append(d).append(' ');
        sb.append(d.contains("c")).append(d.remove("c")).append(d.remove("c")).append(d.isEmpty()).append(d.poll()).append(d.peek()).append(d.pollFirst()).append(d.pollLast()).append(d.peekLast());
        System.out.println(sb);
        for (String op : new String[] {"pop", "remove", "element", "getFirst", "removeLast", "addNull"}) {
            try {
                switch (op) {
                    case "pop" -> d.pop();
                    case "remove" -> d.remove();
                    case "element" -> d.element();
                    case "getFirst" -> d.getFirst();
                    case "removeLast" -> d.removeLast();
                    default -> d.addFirst(null);
                }
                System.out.print(op + ":ok ");
            } catch (NoSuchElementException e) {
                System.out.print(op + ":NSE(" + e.getMessage() + ") ");
            } catch (NullPointerException e) {
                System.out.print(op + ":NPE ");
            }
        }
        System.out.println(d);
        for (int i = 0; i < 20; i++) {
            if (i % 3 == 0) {
                d.addFirst("f" + i);
            } else {
                d.addLast("l" + i);
            }
            if (i % 5 == 4) {
                d.pollFirst();
                d.pollLast();
            }
        }
        StringBuilder order = new StringBuilder();
        for (String s : d) {
            order.append(s).append(',');
        }
        order.append(" | ");
        for (Iterator<String> it = d.descendingIterator(); it.hasNext();) {
            String s = it.next();
            if (s.startsWith("f")) {
                it.remove();
            } else {
                order.append(s).append(',');
            }
        }
        d.removeIf(s -> s.endsWith("7"));
        d.removeFirstOccurrence("l10");
        d.removeLastOccurrence("l1");
        System.out.println(order + " " + d + " " + d.size());
    }

    public static void main(String[] args) {
        drive("ArrayDeque", new ArrayDeque<>());
        drive("LinkedList", new LinkedList<>());
        Queue<Integer> queue = new LinkedList<>();
        for (int i = 0; i < 5; i++) {
            queue.offer(i * i);
        }
        int total = 0;
        while (!queue.isEmpty()) {
            total += queue.poll();
            if (total == 5) {
                queue.add(100);
            }
        }
        LinkedList<Integer> ll = new LinkedList<>(java.util.List.of(3, 1, 2));
        ll.add(1, 9);
        ll.addFirst(0);
        ll.removeLastOccurrence(2);
        ll.set(2, 7);
        Deque<Integer> stack = new ArrayDeque<>(java.util.List.of(1, 2, 3));
        stack.push(4);
        System.out.println(total + " " + ll + " " + ll.get(3) + ll.indexOf(7) + ll.getFirst() + ll.peekLast() + " " + stack + " " + stack.pop() + stack.peek() + " " + new ArrayDeque<>(ll).equals(new ArrayDeque<>(ll)) + " " + ll.equals(java.util.List.of(0, 3, 7, 1)) + " " + new ArrayDeque<String>(4).size());
    }
}
