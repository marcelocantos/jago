package cases.control_flow;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static int sideEffects = 0;

    static boolean touch(boolean v) {
        sideEffects++;
        return v;
    }

    static String grid() {
        StringBuilder sb = new StringBuilder();
        outer:
        for (int i = 0; i < 4; i++) {
            for (int j = 0; j < 4; j++) {
                if (j == 2) {
                    continue outer;
                }
                if (i == 3) {
                    break outer;
                }
                sb.append(i).append(j).append(' ');
            }
            sb.append("never ");
        }
        return sb.toString();
    }

    static int labeledBlock(int x) {
        int result = 0;
        check:
        {
            if (x < 0) {
                result = -1;
                break check;
            }
            if (x == 0) {
                break check;
            }
            result = x * 2;
        }
        return result;
    }

    static int whileLabels() {
        int n = 0;
        int i = 0;
        loop:
        while (true) {
            i++;
            int j = 0;
            do {
                j++;
                if (j == 3) {
                    continue loop;
                }
                if (i == 4) {
                    break loop;
                }
                n += j;
            } while (j < 5);
        }
        return n * 100 + i;
    }

    public static void main(String[] args) {
        System.out.println(grid());
        System.out.println(labeledBlock(-5) + " " + labeledBlock(0) + " " + labeledBlock(7));
        System.out.println(whileLabels());
        boolean r1 = touch(false) && touch(true);
        boolean r2 = touch(true) || touch(false);
        boolean r3 = touch(false) & touch(true);
        boolean r4 = touch(true) | touch(false);
        boolean r5 = touch(true) ^ touch(true);
        System.out.println(r1 + " " + r2 + " " + r3 + " " + r4 + " " + r5 + " " + sideEffects);
        int x = 5;
        String kind = x > 3 ? x > 4 ? "big" : "mid" : "small";
        System.out.println(kind);
        int y = x > 3 ? 10 : 20;
        long z = x > 100 ? 1 : 2L;
        Object o = x > 3 ? "str" : 42;
        System.out.println(y + " " + z + " " + o);
        var list = new ArrayList<String>();
        var count = 0;
        for (var word : new String[] {"a", "bb", "ccc"}) {
            list.add(word);
            count += word.length();
        }
        System.out.println(list + " " + count);
        int[] nums = {5, 3, 8};
        int total = 0;
        for (int v : nums) {
            total += v;
            v = 0;
        }
        System.out.println(total + " " + nums[0]);
        int[][] matrix = new int[3][4];
        matrix[1][2] = 7;
        int[][] jag = {{1}, {2, 3}, {}};
        long cells = 0;
        for (int[] row : matrix) {
            cells += row.length;
        }
        System.out.println(cells + " " + matrix[1][2] + " " + jag[1][1] + " " + jag[2].length + " " + jag.length);
        String[][] names = new String[2][];
        System.out.println(names[0] == null);
        String[] strs = new String[2];
        System.out.println(strs[0] + " " + strs.length);
        int i = 0;
        i = i++;
        System.out.println(i);
        int a = 1;
        int b = a++ + a++ * ++a;
        System.out.println(a + " " + b);
        int[] arr = new int[3];
        int idx = 0;
        arr[idx++] = idx;
        arr[idx] = idx++;
        System.out.println(arr[0] + " " + arr[1] + " " + arr[2] + " " + idx);
        int c;
        int d = (c = 5) + c;
        System.out.println(c + " " + d);
        int e = 3, f = 4, g;
        e = f = g = 9;
        System.out.println(e + f + g);
        List<Integer> chain = new ArrayList<>();
        for (int k = 10; k > 0; k -= 3) {
            if (k == 7) continue;
            chain.add(k);
        }
        System.out.println(chain);
        for (int p = 0, q = 10; p < q; p++, q--) {
            if (p + q != 10) System.out.println("bug");
        }
        int steps = 0;
        for (;;) {
            if (++steps > 4) break;
        }
        System.out.println(steps);
        char ch = 'a';
        ch += 2;
        ch++;
        short sh = 1;
        sh += 70000;
        byte by = 10;
        by *= 30;
        int in = 10;
        in *= 1.5;
        in -= 0.9;
        long lg = 3;
        lg <<= 62;
        float fl = 10;
        fl /= 4;
        double db = 7;
        db %= 2.5;
        System.out.println(ch + " " + sh + " " + by + " " + in + " " + lg + " " + fl + " " + db);
        String text = """
            Hello,
              "World"\tTab
            end\
             joined
            """;
        System.out.print(text);
        System.out.println(text.length());
    }
}
