package chain;

/** The innermost class calls a private method of the middle class.
 *  That method's body calls a private method of the outer class, so
 *  one accessor's target itself calls another accessor. */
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
