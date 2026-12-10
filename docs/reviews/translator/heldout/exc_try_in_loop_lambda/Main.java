package cases.exc_try_in_loop_lambda;

import java.util.function.IntUnaryOperator;

public class Main {
    public static void main(String[] args) {
        // try/catch/finally inside lambda
        IntUnaryOperator fn = x -> {
            try {
                if (x == 0) throw new IllegalArgumentException("zero");
                return 100 / x;
            } catch (IllegalArgumentException e) {
                return -1;
            } finally {
                System.out.println("lambda-fin:" + x);
            }
        };
        System.out.println("fn(5)=" + fn.applyAsInt(5) + " fn(0)=" + fn.applyAsInt(0));

        // yield out of try/finally inside switch expression
        for (int k : new int[]{1, 2, 3}) {
            String r = switch (k) {
                case 1 -> {
                    try {
                        yield "one";
                    } finally {
                        System.out.println("sw-fin:1");
                    }
                }
                case 2 -> {
                    try {
                        throw new RuntimeException("two");
                    } catch (RuntimeException e) {
                        yield "caught:" + e.getMessage();
                    } finally {
                        System.out.println("sw-fin:2");
                    }
                }
                default -> "other";
            };
            System.out.println("sw(" + k + ")=" + r);
        }

        // Labeled break/continue crossing nested try/finally and synchronized
        Object lock = new Object();
        StringBuilder trace = new StringBuilder();
        outer:
        for (int i = 0; i < 3; i++) {
            try {
                synchronized (lock) {
                    for (int j = 0; j < 3; j++) {
                        try {
                            trace.append(i).append(':').append(j).append(' ');
                            if (i == 0 && j == 1) continue outer;
                            if (i == 1 && j == 1) break outer;
                        } finally {
                            trace.append("if(").append(i).append(',').append(j).append(") ");
                        }
                    }
                }
            } finally {
                trace.append("of(").append(i).append(") ");
            }
        }
        System.out.println("trace=" + trace.toString().trim());
        System.out.println("holdsLockAfter=" + Thread.holdsLock(lock));
    }
}
