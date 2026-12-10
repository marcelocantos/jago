package cases.shell_probe_reviewer;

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

    public static class ShellExc extends RuntimeException {
        public ShellExc(String m) { super(m); }
    }

    public enum ShellEnum { A, B }

    public interface ShellDefault {
        default int twice(int x) { return 2 * x; }
    }

    public static class ShellFields {
        public static int COUNT = 3;
        public static final int CONST = 7;
        public int value;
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

        public int readShellStatic() { return ShellFields.COUNT; }
        public int readShellConst() { return ShellFields.CONST; }
        public int readShellField(ShellFields f) { return f.value; }
        public void writeShellField(ShellFields f) { f.value = 3; }
        public Object newShell() { return new ShellOther(); }
        public void throwsShell() { throw new ShellExc("x"); }
        public String catchesShell() { try { return "ok"; } catch (ShellExc e) { return e.getMessage(); } }
        public int switchesOnShell(ShellEnum e) { switch (e) { case A: return 1; default: return 2; } }
        public Object shellEnumConstant() { return ShellEnum.A; }
        public int usesShellDefault(ShellDefault d) { return d.twice(3); }
        public Object shellArray() { return new ShellOther[2]; }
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
