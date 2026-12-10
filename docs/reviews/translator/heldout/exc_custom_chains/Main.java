package cases.exc_custom_chains;

public class Main {
    static class AppException extends Exception {
        AppException() { super(); }
        AppException(String msg) { super(msg); }
        AppException(Throwable cause) { super(cause); }
        AppException(String msg, Throwable cause) { super(msg, cause); }
    }

    static class SubAppException extends AppException {
        final int code;
        SubAppException(int code, String msg, Throwable cause) {
            super(msg, cause);
            this.code = code;
        }
    }

    static void show(String tag, Throwable t) {
        System.out.println(tag
            + " msg=" + t.getMessage()
            + " str=" + t.toString()
            + " cause=" + (t.getCause() == null ? "null" : t.getCause().toString()));
    }

    public static void main(String[] args) {
        Throwable root = new IllegalArgumentException("bad arg");
        show("e0", new AppException());
        show("e1", new AppException("hello"));
        show("e2", new AppException(root));
        show("e3", new AppException("wrapped", root));
        show("e4", new AppException((Throwable) null));
        SubAppException sub = new SubAppException(404, "not found", root);
        show("sub", sub);
        System.out.println("sub.code=" + sub.code);

        // initCause
        AppException ic = new AppException("late");
        ic.initCause(root);
        show("initCause", ic);
        try {
            ic.initCause(new RuntimeException("twice"));
        } catch (IllegalStateException e) {
            System.out.println("initCause twice: " + e.getClass().getSimpleName());
        }
        try {
            AppException self = new AppException("self");
            self.initCause(self);
        } catch (IllegalArgumentException e) {
            System.out.println("initCause self: " + e.getClass().getSimpleName());
        }
    }
}
