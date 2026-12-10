package cases.exc_finally_override;

public class Main {
    static int finallyOverridesReturn() {
        try {
            return 1;
        } finally {
            return 2;
        }
    }

    static int finallySwallowsThrow() {
        try {
            throw new IllegalStateException("swallowed");
        } finally {
            return 3;
        }
    }

    static int finallyOverridesThrow() {
        try {
            throw new IllegalStateException("first");
        } finally {
            throw new IllegalArgumentException("second");
        }
    }

    static String finallyBreakInLoop() {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < 3; i++) {
            try {
                sb.append("try").append(i).append(',');
                if (i == 1) throw new RuntimeException("boom");
                return "ret" + i;
            } finally {
                sb.append("fin").append(i).append(',');
                if (i == 0) continue;
                if (i == 1) break;
            }
        }
        return sb.toString();
    }

    static int nestedFinallyReturn() {
        int x = 0;
        try {
            try {
                x = 1;
                return x;
            } finally {
                x = 2; // does NOT change already-evaluated return value 1!
            }
        } finally {
            x = 3; // still returns 1!
        }
    }

    public static void main(String[] args) {
        System.out.println("overrideRet=" + finallyOverridesReturn());
        System.out.println("swallowThrow=" + finallySwallowsThrow());
        try {
            finallyOverridesThrow();
        } catch (Throwable t) {
            System.out.println("overrideThrow=" + t.getClass().getSimpleName() + ":" + t.getMessage());
        }
        System.out.println("breakInLoop=" + finallyBreakInLoop());
        System.out.println("nestedRetVal=" + nestedFinallyReturn());
    }
}
