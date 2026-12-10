package cases.recursion;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static int ackermann(int m, int n) {
        if (m == 0) {
            return n + 1;
        }
        if (n == 0) {
            return ackermann(m - 1, 1);
        }
        return ackermann(m - 1, ackermann(m, n - 1));
    }

    static boolean isEven(int n) {
        return n == 0 || isOdd(n - 1);
    }

    static boolean isOdd(int n) {
        return n != 0 && isEven(n - 1);
    }

    static long sumTo(int n) {
        return n == 0 ? 0 : n + sumTo(n - 1);
    }

    static void hanoi(int n, char from, char to, char via, List<String> moves) {
        if (n == 0) {
            return;
        }
        hanoi(n - 1, from, via, to, moves);
        moves.add(n + ":" + from + to);
        hanoi(n - 1, via, to, from, moves);
    }

    static String reverse(String s) {
        return s.isEmpty() ? "" : reverse(s.substring(1)) + s.charAt(0);
    }

    static int depth(Object o) {
        if (o instanceof List<?> l) {
            int max = 0;
            for (Object e : l) {
                max = Math.max(max, depth(e));
            }
            return max + 1;
        }
        return 0;
    }

    static void subsets(int[] items, int i, List<Integer> cur, List<String> out) {
        if (i == items.length) {
            out.add(cur.toString());
            return;
        }
        subsets(items, i + 1, cur, out);
        cur.add(items[i]);
        subsets(items, i + 1, cur, out);
        cur.remove(cur.size() - 1);
    }

    static int queens(int n, int row, int cols, int d1, int d2) {
        if (row == n) {
            return 1;
        }
        int count = 0;
        for (int c = 0; c < n; c++) {
            int a = 1 << c, b = 1 << (row + c), d = 1 << (row - c + n);
            if ((cols & a) == 0 && (d1 & b) == 0 && (d2 & d) == 0) {
                count += queens(n, row + 1, cols | a, d1 | b, d2 | d);
            }
        }
        return count;
    }

    public static void main(String[] args) {
        List<String> moves = new ArrayList<>();
        hanoi(4, 'A', 'C', 'B', moves);
        List<String> subsets = new ArrayList<>();
        subsets(new int[] {1, 2, 3}, 0, new ArrayList<>(), subsets);
        System.out.println(ackermann(2, 3) + " " + ackermann(3, 3) + " " + isEven(1000) + isOdd(7) + " " + sumTo(5000) + " " + moves.size() + moves.subList(0, 5) + " " + reverse("recursion") + " " + depth(List.of(1, List.of(2, List.of(3, List.of())), List.of())) + " " + subsets + " " + queens(6, 0, 0, 0, 0) + " " + queens(8, 0, 0, 0, 0));
    }
}
