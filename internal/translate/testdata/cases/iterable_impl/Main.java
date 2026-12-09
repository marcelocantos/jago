package cases.iterable_impl;

import java.util.Iterator;
import java.util.NoSuchElementException;
import java.util.function.Consumer;

public class Main {
    static class Range implements Iterable<Integer> {
        final int from, to;

        Range(int from, int to) {
            this.from = from;
            this.to = to;
        }

        @Override
        public Iterator<Integer> iterator() {
            return new Iterator<Integer>() {
                int next = from;

                @Override
                public boolean hasNext() {
                    return next < to;
                }

                @Override
                public Integer next() {
                    if (next >= to) {
                        throw new NoSuchElementException("range exhausted");
                    }
                    return next++;
                }
            };
        }
    }

    static class Chain<T> implements Iterable<T> {
        private Node<T> head;
        private int size;

        private static class Node<T> {
            final T value;
            Node<T> next;

            Node(T value) {
                this.value = value;
            }
        }

        Chain<T> add(T v) {
            Node<T> n = new Node<>(v);
            if (head == null) {
                head = n;
            } else {
                Node<T> cur = head;
                while (cur.next != null) {
                    cur = cur.next;
                }
                cur.next = n;
            }
            size++;
            return this;
        }

        @Override
        public Iterator<T> iterator() {
            return new ChainIterator();
        }

        private class ChainIterator implements Iterator<T> {
            Node<T> cur = head;

            public boolean hasNext() {
                return cur != null;
            }

            public T next() {
                T v = cur.value;
                cur = cur.next;
                return v;
            }
        }
    }

    public static void main(String[] args) {
        int total = 0;
        for (int v : new Range(1, 5)) {
            total += v;
        }
        System.out.println(total);
        Range empty = new Range(3, 3);
        for (Integer v : empty) {
            System.out.println("never " + v);
        }
        Iterator<Integer> it = new Range(0, 2).iterator();
        System.out.println(it.next() + " " + it.next() + " " + it.hasNext());
        try {
            it.next();
        } catch (NoSuchElementException e) {
            System.out.println(e.getMessage());
        }
        try {
            it.remove();
        } catch (UnsupportedOperationException e) {
            System.out.println("remove unsupported: " + e.getMessage());
        }
        Chain<String> chain = new Chain<String>().add("a").add("b").add("c");
        StringBuilder sb = new StringBuilder();
        for (String s : chain) {
            for (String t : chain) {
                sb.append(s).append(t).append(' ');
            }
        }
        System.out.println(sb + "" + chain.size);
        Consumer<String> printer = s -> System.out.print("[" + s + "]");
        chain.forEach(printer);
        System.out.println();
        new Range(7, 10).forEach(n -> System.out.print(n * n + ","));
        System.out.println();
        Iterable<Integer> lambda = () -> new Range(0, 3).iterator();
        for (int v : lambda) {
            System.out.print(v);
        }
        System.out.println();
    }
}
