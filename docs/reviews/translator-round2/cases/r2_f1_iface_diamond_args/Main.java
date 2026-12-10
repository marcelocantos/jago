package cases.r2_f1_iface_diamond_args;

/** F1 variation: diamond super calls that pass an argument and combine both parents. */
public class Main {
    interface P {
        default int f(int x) { return x + 1; }
    }
    interface Q extends P {
        @Override default int f(int x) { return P.super.f(x) * 2; }
    }
    interface R extends P {
        @Override default int f(int x) { return P.super.f(x) + 3; }
    }
    interface S extends Q, R {
        @Override default int f(int x) { return Q.super.f(x) + R.super.f(x); }
    }
    static class T implements S {}

    public static void main(String[] args) {
        S s = new T();
        System.out.println(s.f(10));
        System.out.println(s.f(0));
        P p = s;
        System.out.println(p.f(-4));
    }
}
