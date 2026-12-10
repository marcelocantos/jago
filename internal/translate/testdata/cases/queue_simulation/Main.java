package cases.queue_simulation;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.Deque;
import java.util.LinkedList;
import java.util.List;
import java.util.Queue;
import java.util.TreeMap;

public class Main {
    record Job(int id, int arrival, int duration, int priority) {
    }

    static List<Job> jobs() {
        List<Job> out = new ArrayList<>();
        int seed = 7;
        int t = 0;
        for (int i = 0; i < 12; i++) {
            seed = (seed * 1103515245 + 12345) & 0x7fffffff;
            t += seed % 4;
            out.add(new Job(i, t, 1 + (seed >> 8) % 5, (seed >> 16) % 3));
        }
        return out;
    }

    static String fifo(List<Job> jobs) {
        Queue<Job> queue = new LinkedList<>();
        int clock = 0, next = 0, busyUntil = 0;
        long totalWait = 0;
        StringBuilder order = new StringBuilder();
        while (next < jobs.size() || !queue.isEmpty()) {
            while (next < jobs.size() && jobs.get(next).arrival() <= clock) {
                queue.offer(jobs.get(next++));
            }
            if (clock >= busyUntil && !queue.isEmpty()) {
                Job j = queue.poll();
                totalWait += clock - j.arrival();
                busyUntil = clock + j.duration();
                order.append(j.id()).append(' ');
            }
            clock++;
        }
        return order + "wait=" + totalWait + " end=" + busyUntil;
    }

    static String byPriority(List<Job> jobs) {
        TreeMap<Integer, Deque<Job>> levels = new TreeMap<>(Comparator.reverseOrder());
        int clock = 0, next = 0, busyUntil = 0, waiting = 0;
        StringBuilder order = new StringBuilder();
        while (next < jobs.size() || waiting > 0) {
            while (next < jobs.size() && jobs.get(next).arrival() <= clock) {
                Job j = jobs.get(next++);
                levels.computeIfAbsent(j.priority(), k -> new ArrayDeque<>()).addLast(j);
                waiting++;
            }
            if (clock >= busyUntil && waiting > 0) {
                Integer level = levels.firstKey();
                Deque<Job> q = levels.get(level);
                Job j = q.pollFirst();
                if (q.isEmpty()) {
                    levels.remove(level);
                }
                waiting--;
                busyUntil = clock + j.duration();
                order.append(j.id()).append(':').append(j.priority()).append(' ');
            }
            clock++;
        }
        return order + "end=" + busyUntil;
    }

    static String roundRobin(List<Job> jobs, int quantum) {
        Deque<int[]> ready = new ArrayDeque<>();
        for (Job j : jobs) {
            ready.add(new int[] {j.id(), j.duration()});
        }
        StringBuilder finished = new StringBuilder();
        int clock = 0;
        while (!ready.isEmpty()) {
            int[] cur = ready.pollFirst();
            int run = Math.min(quantum, cur[1]);
            clock += run;
            cur[1] -= run;
            if (cur[1] > 0) {
                ready.addLast(cur);
            } else {
                finished.append(cur[0]).append('@').append(clock).append(' ');
            }
        }
        return finished.toString().trim();
    }

    public static void main(String[] args) {
        List<Job> jobs = jobs();
        System.out.println(jobs.subList(0, 4));
        System.out.println(fifo(jobs));
        System.out.println(byPriority(jobs));
        System.out.println(roundRobin(jobs.subList(0, 6), 2));
        Deque<Integer> window = new ArrayDeque<>();
        StringBuilder maxes = new StringBuilder();
        int[] values = {4, 2, 12, 3, 8, 7, 1, 9, 9, 5};
        for (int i = 0; i < values.length; i++) {
            while (!window.isEmpty() && values[window.peekLast()] <= values[i]) {
                window.pollLast();
            }
            window.addLast(i);
            if (window.peekFirst() <= i - 3) {
                window.pollFirst();
            }
            if (i >= 2) {
                maxes.append(values[window.peekFirst()]).append(' ');
            }
        }
        System.out.println(maxes + "" + window);
    }
}
