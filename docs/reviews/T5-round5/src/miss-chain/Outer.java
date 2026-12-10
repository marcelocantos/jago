package chain;

/** Same nesting as the match program, plus Long.bitCount, which the
 *  jar never calls. */
public class Outer {
    private void hidden() {}

    private int n = 1;

    private static void stat() {}

    public class Mid {
        private void midHidden() {
            hidden();
            n++;
        }

        public class Inner {
            public int go() {
                hidden();
                midHidden();
                stat();
                Long.bitCount(1L);
                n += 2;
                n++;
                return n;
            }
        }

        public int midGo() {
            return new Inner().go();
        }
    }

    public int top() {
        return new Mid().new Inner().go();
    }
}
