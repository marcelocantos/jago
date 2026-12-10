package cases.shell_probe;

public class Main {
    // Unrequested classes that become shells when only Requested is translated:
    public static class ShellBase {
        public static int BAD = 0;
        static {
            // Unmodelled construct inside shell's static init
            BAD = Runtime.getRuntime().availableProcessors();
        }
        public int baseField = 10;
        public int baseMethod() { return 42; }
    }

    public interface ShellSam {
        int apply(int x);
    }

    public static class ShellOther {
        public static int staticMethod() { return 99; }
    }

    // Requested classes:
    public static class RequestedSub extends ShellBase {
        public RequestedSub() {
            super();
        }
        public int useSuperMethod() {
            return super.baseMethod();
        }
    }

    public static class RequestedCaller {
        public ShellOther fieldOfShellType;
        public ShellSam samField;

        public Class<?> getShellClassLiteral() {
            return ShellOther.class;
        }

        public ShellSam makeShellLambda() {
            return x -> x + 1;
        }

        public int callShellStatic() {
            return ShellOther.staticMethod();
        }

        public boolean checkInstanceOf(Object o) {
            return o instanceof ShellOther;
        }

        public ShellOther castToShell(Object o) {
            return (ShellOther) o;
        }
    }

    public static void main(String[] args) {
        RequestedCaller rc = new RequestedCaller();
        System.out.println(rc.getShellClassLiteral().getName());
        ShellSam s = rc.makeShellLambda();
        System.out.println(s.apply(5));
        RequestedSub sub = new RequestedSub();
        System.out.println(sub.baseField);
    }
}
