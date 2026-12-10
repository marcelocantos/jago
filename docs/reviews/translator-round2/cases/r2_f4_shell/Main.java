package cases.r2_f4_shell;

/** Only Main is requested. Shell is a shell: literal, lambda and static call. */
public class Main {
    public static void main(String[] args) {
        System.out.println("host");
    }

    public Class<?> lit() { return Shell.class; }

    public Shell.Sam lam() { return x -> x + 1; }

    public int call() { return Shell.stat(); }
}
