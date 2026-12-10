package cases.exc_uncaught_exit;

public class Main {
    public static void main(String[] args) {
        System.out.println("before uncaught");
        throw new IllegalStateException("fatal failure");
    }
}
