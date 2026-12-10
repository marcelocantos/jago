package cases.linked_structures;

import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;
import java.util.NoSuchElementException;
import java.util.function.Consumer;

public class Main {
    static class Tree<T extends Comparable<T>> implements Iterable<T> {
        private class Node {
            T value;
            Node left, right;
            int count = 1;

            Node(T value) {
                this.value = value;
            }
        }

        private Node root;
        private int size;

        boolean add(T value) {
            if (root == null) {
                root = new Node(value);
                size++;
                return true;
            }
            Node cur = root;
            while (true) {
                int c = value.compareTo(cur.value);
                if (c == 0) {
                    cur.count++;
                    return false;
                }
                Node next = c < 0 ? cur.left : cur.right;
                if (next == null) {
                    if (c < 0) {
                        cur.left = new Node(value);
                    } else {
                        cur.right = new Node(value);
                    }
                    size++;
                    return true;
                }
                cur = next;
            }
        }

        int height() {
            return height(root);
        }

        private int height(Node n) {
            return n == null ? 0 : 1 + Math.max(height(n.left), height(n.right));
        }

        void inOrder(Consumer<T> visit) {
            walk(root, visit);
        }

        private void walk(Node n, Consumer<T> visit) {
            if (n != null) {
                walk(n.left, visit);
                visit.accept(n.value);
                walk(n.right, visit);
            }
        }

        T min() {
            if (root == null) {
                throw new NoSuchElementException("empty tree");
            }
            Node n = root;
            while (n.left != null) {
                n = n.left;
            }
            return n.value;
        }

        @Override
        public Iterator<T> iterator() {
            List<T> items = new ArrayList<>();
            inOrder(items::add);
            return items.iterator();
        }
    }

    static class LinkedStack<T> {
        private static class Cell<T> {
            final T value;
            final Cell<T> next;

            Cell(T value, Cell<T> next) {
                this.value = value;
                this.next = next;
            }
        }

        private Cell<T> top;
        private int size;

        void push(T v) {
            top = new Cell<>(v, top);
            size++;
        }

        T pop() {
            if (top == null) {
                throw new IllegalStateException("stack is empty");
            }
            T v = top.value;
            top = top.next;
            size--;
            return v;
        }

        LinkedStack<T> reversed() {
            LinkedStack<T> out = new LinkedStack<>();
            for (Cell<T> c = top; c != null; c = c.next) {
                out.push(c.value);
            }
            return out;
        }

        @Override
        public String toString() {
            StringBuilder sb = new StringBuilder("[");
            for (Cell<T> c = top; c != null; c = c.next) {
                sb.append(c.value).append(c.next == null ? "" : " > ");
            }
            return sb.append("]").toString();
        }
    }

    public static void main(String[] args) {
        Tree<Integer> tree = new Tree<>();
        int added = 0;
        for (int v : new int[] {50, 30, 70, 20, 40, 60, 80, 30, 65, 10, 50}) {
            if (tree.add(v)) {
                added++;
            }
        }
        StringBuilder sb = new StringBuilder();
        tree.inOrder(v -> sb.append(v).append(' '));
        int sum = 0;
        for (int v : tree) {
            sum += v;
        }
        Tree<String> words = new Tree<>();
        for (String w : "the quick brown fox jumps over the lazy dog".split(" ")) {
            words.add(w);
        }
        List<String> sorted = new ArrayList<>();
        words.forEach(sorted::add);
        System.out.println(sb + "" + added + " " + tree.size + " " + tree.height() + " " + tree.min() + " " + sum + " " + sorted + " " + words.height() + " " + words.min() + " " + tree.root.count + " " + tree.root.left.count);
        LinkedStack<String> stack = new LinkedStack<>();
        for (String s : new String[] {"a", "b", "c", "d"}) {
            stack.push(s);
        }
        LinkedStack<String> rev = stack.reversed();
        System.out.println(stack + " " + rev + " " + stack.pop() + stack.pop() + " " + stack.size + " " + rev.pop() + " " + rev);
        try {
            new LinkedStack<Integer>().pop();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        try {
            new Tree<String>().min();
        } catch (NoSuchElementException e) {
            System.out.println(e.getMessage());
        }
    }
}
