package cases.col_priority_queue;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        PriorityQueue<Integer> pq = new PriorityQueue<>();
        pq.add(30);
        pq.add(10);
        pq.add(20);
        pq.add(10);
        List<Integer> out = new ArrayList<>();
        while (!pq.isEmpty()) out.add(pq.poll());
        System.out.println("pq=" + out);

        PriorityQueue<String> rev = new PriorityQueue<>(Comparator.reverseOrder());
        rev.add("a"); rev.add("c"); rev.add("b");
        System.out.println("rev peek=" + rev.peek() + " poll=" + rev.poll() + " " + rev.poll() + " " + rev.poll());

        try {
            pq.add(null);
        } catch (NullPointerException e) {
            System.out.println("pq null: " + e.getClass().getSimpleName());
        }
    }
}
