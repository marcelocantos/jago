package cases.exceptions_basic;

public class Main {
    static class AppException extends RuntimeException {
        final int code;

        AppException(String message, int code) {
            super(message);
            this.code = code;
        }
    }

    static class NotFound extends AppException {
        NotFound(String what) {
            super(what + " not found", 404);
        }
    }

    static int depth = 0;

    static int parse(String s) {
        if (s == null) {
            throw new IllegalArgumentException("null input");
        }
        if (s.isEmpty()) {
            throw new AppException("empty", 400);
        }
        if (s.equals("missing")) {
            throw new NotFound(s);
        }
        return s.length();
    }

    static String attempt(String s) {
        try {
            return "ok " + parse(s);
        } catch (NotFound e) {
            return "not found: " + e.getMessage() + " " + e.code;
        } catch (AppException e) {
            return "app: " + e.getMessage() + " " + e.code;
        } catch (RuntimeException e) {
            return "runtime: " + e.getClass().getName() + ": " + e.getMessage();
        } finally {
            depth++;
        }
    }

    static int finallyOrder() {
        StringBuilder log = new StringBuilder();
        try {
            log.append("try;");
            return log.length();
        } finally {
            log.append("finally;");
            System.out.println(log);
        }
    }

    @SuppressWarnings("finally")
    static int finallyOverrides() {
        try {
            throw new IllegalStateException("lost");
        } finally {
            return 42;
        }
    }

    static int nested() {
        int result = 0;
        for (int i = 0; i < 5; i++) {
            try {
                if (i == 1) {
                    continue;
                }
                if (i == 3) {
                    break;
                }
                result += 10;
            } finally {
                result += 1;
            }
        }
        return result;
    }

    static void rethrow() {
        try {
            try {
                throw new AppException("inner", 1);
            } catch (AppException e) {
                System.out.println("caught " + e.getMessage());
                throw new IllegalStateException("outer", e);
            } finally {
                System.out.println("inner finally");
            }
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage() + " caused by " + e.getCause().getMessage());
            System.out.println(e.getCause() instanceof AppException);
            System.out.println(e);
        }
    }

    public static void main(String[] args) {
        System.out.println(attempt("hello"));
        System.out.println(attempt(""));
        System.out.println(attempt("missing"));
        System.out.println(attempt(null));
        System.out.println(depth);
        System.out.println(finallyOrder());
        System.out.println(finallyOverrides());
        System.out.println(nested());
        rethrow();
        try {
            Object o = null;
            o.toString();
        } catch (NullPointerException e) {
            System.out.println("NPE: " + e.getMessage());
        }
        try {
            int zero = 0;
            System.out.println(1 / zero);
        } catch (ArithmeticException e) {
            System.out.println(e);
        }
        try {
            int[] arr = new int[2];
            arr[2] = 1;
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            Object s = "text";
            Integer n = (Integer) s;
            System.out.println(n);
        } catch (ClassCastException e) {
            System.out.println(e.getMessage());
        }
        try {
            throw new Exception("checked");
        } catch (Exception e) {
            System.out.println(e);
        }
        Throwable t = new NotFound("thing");
        System.out.println(t instanceof AppException);
        System.out.println(t instanceof RuntimeException);
        System.out.println(t instanceof Error);
        System.out.println(t.getMessage());
        System.out.println(new RuntimeException().getMessage());
        System.out.println(new RuntimeException(new IllegalStateException("x")).getMessage());
        throw new NotFound("the end");
    }
}
