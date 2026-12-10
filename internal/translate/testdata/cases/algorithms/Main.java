package cases.algorithms;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Deque;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

public class Main {
    static void quicksort(int[] a, int lo, int hi) {
        if (lo >= hi) {
            return;
        }
        int pivot = a[(lo + hi) >>> 1];
        int i = lo, j = hi;
        while (i <= j) {
            while (a[i] < pivot) {
                i++;
            }
            while (a[j] > pivot) {
                j--;
            }
            if (i <= j) {
                int t = a[i];
                a[i++] = a[j];
                a[j--] = t;
            }
        }
        quicksort(a, lo, j);
        quicksort(a, i, hi);
    }

    static int binarySearch(int[] a, int key) {
        int lo = 0, hi = a.length - 1;
        while (lo <= hi) {
            int mid = (lo + hi) >>> 1;
            if (a[mid] < key) {
                lo = mid + 1;
            } else if (a[mid] > key) {
                hi = mid - 1;
            } else {
                return mid;
            }
        }
        return -(lo + 1);
    }

    static long gcd(long a, long b) {
        return b == 0 ? a : gcd(b, a % b);
    }

    static List<Integer> primes(int limit) {
        boolean[] composite = new boolean[limit + 1];
        List<Integer> out = new ArrayList<>();
        for (int i = 2; i <= limit; i++) {
            if (!composite[i]) {
                out.add(i);
                for (long j = (long) i * i; j <= limit; j += i) {
                    composite[(int) j] = true;
                }
            }
        }
        return out;
    }

    static long fib(int n, Map<Integer, Long> memo) {
        if (n < 2) {
            return n;
        }
        Long cached = memo.get(n);
        if (cached != null) {
            return cached;
        }
        long v = fib(n - 1, memo) + fib(n - 2, memo);
        memo.put(n, v);
        return v;
    }

    static int[][] multiply(int[][] a, int[][] b) {
        int[][] c = new int[a.length][b[0].length];
        for (int i = 0; i < a.length; i++) {
            for (int j = 0; j < b[0].length; j++) {
                for (int k = 0; k < b.length; k++) {
                    c[i][j] += a[i][k] * b[k][j];
                }
            }
        }
        return c;
    }

    static String toRoman(int n) {
        int[] values = {1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1};
        String[] symbols = {"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"};
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < values.length; i++) {
            while (n >= values[i]) {
                sb.append(symbols[i]);
                n -= values[i];
            }
        }
        return sb.toString();
    }

    static boolean balanced(String s) {
        Deque<Character> stack = new ArrayDeque<>();
        for (char c : s.toCharArray()) {
            switch (c) {
                case '(', '[', '{' -> stack.push(c);
                case ')', ']', '}' -> {
                    if (stack.isEmpty()) {
                        return false;
                    }
                    char open = stack.pop();
                    if ("([{".indexOf(open) != ")]}".indexOf(c)) {
                        return false;
                    }
                }
                default -> {
                }
            }
        }
        return stack.isEmpty();
    }

    static int evaluate(String expr) {
        Deque<Integer> values = new ArrayDeque<>();
        for (String token : expr.trim().split("\\s+")) {
            switch (token) {
                case "+" -> values.push(values.pop() + values.pop());
                case "*" -> values.push(values.pop() * values.pop());
                case "-" -> {
                    int b = values.pop(), a = values.pop();
                    values.push(a - b);
                }
                case "/" -> {
                    int b = values.pop(), a = values.pop();
                    values.push(a / b);
                }
                default -> values.push(Integer.parseInt(token));
            }
        }
        return values.pop();
    }

    static List<List<Integer>> permutations(List<Integer> items) {
        List<List<Integer>> out = new ArrayList<>();
        if (items.isEmpty()) {
            out.add(new ArrayList<>());
            return out;
        }
        for (int i = 0; i < items.size(); i++) {
            List<Integer> rest = new ArrayList<>(items);
            Integer head = rest.remove(i);
            for (List<Integer> p : permutations(rest)) {
                p.add(0, head);
                out.add(p);
            }
        }
        return out;
    }

    static int shortestPath(Map<String, List<String>> graph, String from, String to) {
        Deque<String> queue = new ArrayDeque<>();
        Map<String, Integer> dist = new HashMap<>();
        queue.add(from);
        dist.put(from, 0);
        while (!queue.isEmpty()) {
            String cur = queue.poll();
            if (cur.equals(to)) {
                return dist.get(cur);
            }
            for (String next : graph.getOrDefault(cur, List.of())) {
                if (!dist.containsKey(next)) {
                    dist.put(next, dist.get(cur) + 1);
                    queue.add(next);
                }
            }
        }
        return -1;
    }

    static String caesar(String s, int shift) {
        StringBuilder sb = new StringBuilder();
        for (char c : s.toCharArray()) {
            if (Character.isUpperCase(c)) {
                sb.append((char) ('A' + (c - 'A' + shift + 26) % 26));
            } else if (Character.isLowerCase(c)) {
                sb.append((char) ('a' + (c - 'a' + shift + 26) % 26));
            } else {
                sb.append(c);
            }
        }
        return sb.toString();
    }

    static int hash(String s) {
        int h = 0x811c9dc5;
        for (int i = 0; i < s.length(); i++) {
            h ^= s.charAt(i);
            h *= 0x01000193;
        }
        return h;
    }

    static long collatz(long n) {
        long steps = 0;
        while (n != 1) {
            n = (n & 1) == 0 ? n >> 1 : 3 * n + 1;
            steps++;
        }
        return steps;
    }

    public static void main(String[] args) {
        int[] data = new int[40];
        int seed = 12345;
        for (int i = 0; i < data.length; i++) {
            seed = seed * 1103515245 + 12345;
            data[i] = (seed >>> 16) % 1000 - 500;
        }
        int[] sorted = data.clone();
        quicksort(sorted, 0, sorted.length - 1);
        int[] reference = data.clone();
        Arrays.sort(reference);
        System.out.println(Arrays.toString(sorted) + " " + Arrays.equals(sorted, reference) + " " + binarySearch(sorted, sorted[17]) + " " + binarySearch(sorted, 1000) + " " + binarySearch(sorted, -1000) + " " + Arrays.binarySearch(reference, sorted[5]));
        System.out.println(gcd(1071, 462) + " " + gcd(1L << 40, 3L * (1L << 20)) + " " + primes(60) + " " + primes(2000).size() + " " + fib(90, new HashMap<>()) + " " + collatz(27) + " " + collatz(837799));
        int[][] m = {{1, 2}, {3, 4}};
        int[][] p = m;
        for (int i = 0; i < 10; i++) {
            p = multiply(p, m);
        }
        System.out.println(Arrays.deepToString(p) + " " + Arrays.deepToString(multiply(new int[][] {{1, 2, 3}}, new int[][] {{4}, {5}, {6}})) + " " + toRoman(1994) + " " + toRoman(3888) + " " + toRoman(4) + " " + balanced("{[()()]}") + balanced("([)]") + balanced("((") + balanced("") + " " + evaluate("3 4 + 2 * 7 -") + " " + evaluate("100 7 / 3 3 * -"));
        List<List<Integer>> perms = permutations(List.of(1, 2, 3));
        Set<String> unique = new HashSet<>();
        for (List<Integer> perm : perms) {
            unique.add(perm.toString());
        }
        Map<String, List<String>> graph = new HashMap<>();
        graph.put("a", List.of("b", "c"));
        graph.put("b", List.of("d"));
        graph.put("c", List.of("d", "e"));
        graph.put("d", List.of("f"));
        graph.put("e", List.of("f", "a"));
        System.out.println(perms + " " + unique.size() + " " + permutations(List.of(1, 2, 3, 4, 5)).size() + " " + shortestPath(graph, "a", "f") + " " + shortestPath(graph, "e", "d") + " " + shortestPath(graph, "f", "a") + " " + caesar("Hello, World!", 3) + " " + caesar(caesar("Round Trip", 11), -11) + " " + hash("") + " " + hash("jago") + " " + hash("the quick brown fox"));
        StringBuilder triangle = new StringBuilder();
        long[] row = {1};
        for (int n = 0; n < 12; n++) {
            long[] next = new long[row.length + 1];
            next[0] = next[row.length] = 1;
            for (int k = 1; k < row.length; k++) {
                next[k] = row[k - 1] + row[k];
            }
            row = next;
        }
        for (long v : row) {
            triangle.append(v).append(' ');
        }
        long bits = 0;
        for (int i = 0; i < 64; i += 3) {
            bits |= 1L << i;
        }
        System.out.println(triangle + "" + Long.toBinaryString(bits).length() + " " + Long.bitCount(bits) + " " + (bits >>> 61) + " " + (bits >> 63) + " " + (int) (bits ^ (bits >>> 32)) + " " + Long.toHexString(Long.reverse(bits)));
    }
}
