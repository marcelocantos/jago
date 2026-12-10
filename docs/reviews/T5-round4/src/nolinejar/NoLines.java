package noline;

/** Jar copy of NoLines: an extra method, compiled with -g:none
 *  and, in a second jar, with line numbers. */
public class NoLines {
    public int f(int n) {
        return n + 1;
    }

    public int extra() {
        return 2;
    }
}
