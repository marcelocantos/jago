package cases.obj_init_order_inherit;

import java.util.*;

public class Main {
    static final List<String> LOG = new ArrayList<>();
    static final List<Base> ESCAPED = new ArrayList<>();

    static int record(String msg, int val) {
        LOG.add(msg);
        return val;
    }

    static class Base {
        static int bs1 = record("Base.static1", 1);
        static { LOG.add("Base.staticBlock"); }
        int bf1 = record("Base.field1", 10);
        { LOG.add("Base.initBlock bf1=" + bf1); }

        Base() {
            LOG.add("Base.ctor start");
            ESCAPED.add(this); // this escapes during construction!
            describe();        // virtual call from superclass ctor!
            LOG.add("Base.ctor end");
        }

        void describe() {
            LOG.add("Base.describe bf1=" + bf1);
        }
    }

    static class Mid extends Base {
        static int ms1 = record("Mid.static1", 2);
        static { LOG.add("Mid.staticBlock"); }
        int mf1 = record("Mid.field1", 20);
        String ms = "initialized";
        { LOG.add("Mid.initBlock mf1=" + mf1); }

        Mid() {
            LOG.add("Mid.ctor start");
            describe();
            LOG.add("Mid.ctor end");
        }

        @Override void describe() {
            LOG.add("Mid.describe bf1=" + bf1 + " mf1=" + mf1 + " ms=" + ms);
        }
    }

    static class Leaf extends Mid {
        static { LOG.add("Leaf.staticBlock"); }
        int lf1 = record("Leaf.field1", 30);
        final int lconst = 99;
        boolean lflag = true;

        Leaf() {
            LOG.add("Leaf.ctor start");
            describe();
            LOG.add("Leaf.ctor end");
        }

        @Override void describe() {
            LOG.add("Leaf.describe bf1=" + bf1 + " mf1=" + mf1 + " ms=" + ms + " lf1=" + lf1 + " lconst=" + lconst + " lflag=" + lflag);
        }
    }

    public static void main(String[] args) {
        Leaf leaf = new Leaf();
        LOG.add("escapedSame=" + (ESCAPED.get(0) == leaf));
        for (String s : LOG) {
            System.out.println(s);
        }
    }
}
