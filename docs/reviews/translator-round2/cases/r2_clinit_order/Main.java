package cases.r2_clinit_order;

/** Initialisation order, and a constant variable that must not run <clinit>. */
public class Main {
    static class Log {
        static StringBuilder sb = new StringBuilder();
        static int mark(String s) {
            sb.append(s).append(' ');
            return 1;
        }
    }
    interface IA {
        int A = Log.mark("IA");
        default String d() { return "ia"; }
    }
    interface IB extends IA {
        int B = Log.mark("IB");
    }
    static class C implements IB {
        static int Ck = Log.mark("C");
        static String via() { return "c"; }
    }
    static class Const {
        static final int K = 4;
        static final String S = "s";
        static { Log.mark("CONST"); }
    }
    static class NotConst {
        static final int K = Math.abs(1);
        static { Log.mark("NOT"); }
    }

    public static void main(String[] args) {
        System.out.println("const " + Const.K + Const.S + " log=" + Log.sb);
        System.out.println("not " + NotConst.K + " log=" + Log.sb);
        System.out.println("iface " + IB.B + " log=" + Log.sb);
        System.out.println("class " + C.Ck + " " + new C().d() + " log=" + Log.sb);
    }
}
