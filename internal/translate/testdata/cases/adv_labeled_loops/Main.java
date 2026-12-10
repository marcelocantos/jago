package cases.adv_labeled_loops;

// Labelled break and continue across nested loops and switch, a labelled
// block, loops whose condition has side effects, and do-while with
// continue (which jumps to the condition).
public class Main {
    static int calls;
    static boolean cond(int i) { calls++; return i < 3; }

    public static void main(String[] args) {
        StringBuilder b = new StringBuilder();
        outer:
        for (int i = 0; i < 4; i++) {
            inner:
            for (int j = 0; j < 4; j++) {
                switch (j) {
                    case 1: continue inner;
                    case 2: if (i == 2) break outer; continue outer;
                    default: b.append(i).append(j).append(' ');
                }
            }
        }
        System.out.println(b);
        block: {
            if (b.length() > 3) break block;
            System.out.println("not reached");
        }
        int i = 0;
        while (cond(i)) i++;
        do { i++; if (i < 6) continue; } while (cond(i - 10) && i < 8);
        System.out.println(i + " " + calls);
    }
}
