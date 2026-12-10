package cases.finally_flow;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static final List<String> log = new ArrayList<>();

    static int returns(int mode) {
        try {
            if (mode == 0) {
                return 1;
            }
            if (mode == 1) {
                throw new IllegalStateException("thrown");
            }
            log.add("fell through");
        } catch (IllegalStateException e) {
            log.add("caught");
            if (mode == 1) {
                return 2;
            }
        } finally {
            log.add("finally " + mode);
        }
        return 3;
    }

    static String loops() {
        StringBuilder sb = new StringBuilder();
        outer:
        for (int i = 0; i < 5; i++) {
            try {
                if (i == 1) {
                    continue;
                }
                if (i == 3) {
                    break;
                }
                for (int j = 0; j < 3; j++) {
                    try {
                        if (j == 1) {
                            continue outer;
                        }
                        sb.append(i).append(j).append(' ');
                    } finally {
                        sb.append("f").append(j).append(' ');
                    }
                }
            } finally {
                sb.append("F").append(i).append(' ');
            }
        }
        return sb.toString().trim();
    }

    static int nestedFinally() {
        int x = 0;
        try {
            try {
                x += 1;
                throw new RuntimeException("inner");
            } finally {
                x += 10;
                log.add("inner finally");
            }
        } catch (RuntimeException e) {
            x += 100;
            log.add("outer catch " + e.getMessage());
        } finally {
            x += 1000;
            log.add("outer finally");
        }
        return x;
    }

    static String finallyThrows() {
        try {
            try {
                throw new IllegalArgumentException("first");
            } finally {
                throw new IllegalStateException("from finally");
            }
        } catch (RuntimeException e) {
            return e.getClass().getSimpleName() + ":" + e.getMessage() + ":" + e.getSuppressed().length;
        }
    }

    static int counter;

    static int sideEffects() {
        try {
            return counter++;
        } finally {
            counter += 10;
        }
    }

    static int[] arrayReturn() {
        int[] a = {1};
        try {
            return a;
        } finally {
            a[0] = 99;
        }
    }

    static String whileTry() {
        StringBuilder sb = new StringBuilder();
        int attempts = 0;
        while (true) {
            try {
                attempts++;
                if (attempts < 3) {
                    throw new RuntimeException("retry " + attempts);
                }
                sb.append("ok@").append(attempts);
                break;
            } catch (RuntimeException e) {
                sb.append(e.getMessage()).append(';');
            } finally {
                sb.append('.');
            }
        }
        return sb.toString();
    }

    static String switchInTry(String s) {
        try {
            switch (s) {
                case "a":
                    return "A";
                case "b":
                    throw new UnsupportedOperationException("b");
                default:
                    break;
            }
            return "default";
        } catch (UnsupportedOperationException e) {
            return "caught " + e.getMessage();
        } finally {
            log.add("switch " + s);
        }
    }

    public static void main(String[] args) {
        System.out.println(returns(0) + " " + returns(1) + " " + returns(2) + " " + log);
        log.clear();
        System.out.println(loops());
        System.out.println(nestedFinally() + " " + log + " " + finallyThrows());
        log.clear();
        int first = sideEffects();
        int second = sideEffects();
        System.out.println(first + " " + second + " " + counter + " " + arrayReturn()[0] + " " + whileTry() + " " + switchInTry("a") + switchInTry("b") + switchInTry("c") + " " + log);
        int total = 0;
        for (int i = 0; i < 4; i++) {
            try {
                if (i % 2 == 0) {
                    throw new Exception("e" + i);
                }
                total += i;
            } catch (Exception e) {
                total += 100;
                continue;
            } finally {
                total += 1000;
            }
            total += 10000;
        }
        Object lock = new Object();
        int guarded = 0;
        for (int i = 0; i < 3; i++) {
            synchronized (lock) {
                try {
                    if (i == 1) {
                        continue;
                    }
                    guarded += i;
                } finally {
                    guarded += 10;
                }
            }
        }
        System.out.println(total + " " + guarded);
    }
}
