package cases.labeled_flow;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static String classify(int n) {
        StringBuilder sb = new StringBuilder();
        block:
        {
            if (n < 0) {
                sb.append("neg");
                break block;
            }
            if (n == 0) {
                sb.append("zero");
                break block;
            }
            sb.append("pos");
            inner:
            {
                if (n % 2 == 0) {
                    sb.append("-even");
                    break inner;
                }
                sb.append("-odd");
                if (n > 100) {
                    break block;
                }
                sb.append("-small");
            }
            sb.append("-end");
        }
        return sb.append('.').toString();
    }

    static int search(int[][] grid, int target) {
        int steps = 0;
        found:
        for (int i = 0; i < grid.length; i++) {
            for (int j = 0; j < grid[i].length; j++) {
                steps++;
                if (grid[i][j] < 0) {
                    continue found;
                }
                if (grid[i][j] == target) {
                    steps += 1000;
                    break found;
                }
            }
            steps += 100;
        }
        return steps;
    }

    public static void main(String[] args) {
        System.out.println(classify(-5) + classify(0) + classify(4) + classify(7) + classify(101));
        int[][] grid = {{1, 2, 3}, {4, -1, 5}, {6, 7, 8}, {9}};
        System.out.println(search(grid, 7) + " " + search(grid, 5) + " " + search(grid, 42) + " " + search(grid, 1));

        StringBuilder out = new StringBuilder();
        for (int i = 0, j = 10; i < j; i += 3, j--) {
            out.append(i).append(':').append(j).append(' ');
        }
        int k = 0;
        do {
            k++;
            if (k % 2 == 0) {
                continue;
            }
            out.append('d').append(k);
        } while (k < 6);
        int w = 10;
        while (true) {
            if (--w < 7) {
                break;
            }
            out.append('w').append(w);
        }
        for (;;) {
            if (w++ > 8) {
                break;
            }
        }
        System.out.println(out + " " + k + " " + w);

        List<String> log = new ArrayList<>();
        outer:
        for (String word : new String[] {"alpha", "beta", "stop", "gamma"}) {
            switch (word.length()) {
                case 5:
                    log.add("five:" + word);
                    if (word.startsWith("g")) {
                        break outer;
                    }
                    continue outer;
                case 4:
                    if (word.equals("stop")) {
                        log.add("skipping");
                        break;
                    }
                    log.add("four:" + word);
                    // falls through
                default:
                    log.add("default:" + word);
            }
            log.add("after:" + word);
        }
        System.out.println(log);

        int total = 0;
        for (int i = 0; i < 5; i++) {
            int add = switch (i) {
                case 0, 1 -> 1;
                case 2 -> {
                    if (total > 1) {
                        yield 10;
                    }
                    yield 20;
                }
                default -> {
                    int t = 0;
                    for (int q = 0; q < i; q++) {
                        if (q == 2) {
                            continue;
                        }
                        t += q;
                    }
                    yield t;
                }
            };
            total += add;
        }
        System.out.println(total);

        long count = 0;
        loop:
        for (long a = 1; ; a *= 3) {
            for (long b = a; b > 0; b /= 2) {
                count++;
                if (count > 40) {
                    break loop;
                }
            }
        }
        System.out.println(count);
        int x = 0;
        if (x == 0) x = 1; else x = 2;
        if (x == 1) if (count > 100) x = 3; else x = 4;
        for (int i = 0; i < 3; i++) x += i;
        while (x < 20) x *= 2;
        System.out.println(x);
    }
}
