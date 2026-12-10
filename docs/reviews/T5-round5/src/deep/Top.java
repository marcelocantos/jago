package deep;

/** The outer class calls a private method of an inner class, which
 *  javac exposes through an accessor, and that method calls another
 *  private method through a second accessor. */
public class Top {
    private class Mid {
        private class Inner {
            private int secret() {
                return 1;
            }

            private int v = 2;
        }

        private Inner in = new Inner();

        private int mid() {
            return in.secret() + in.v;
        }
    }

    private Mid m = new Mid();

    public int go() {
        return m.mid();
    }
}
