package r3;

/** Library copy. The body calls Integer.valueOf and intValue. */
public class Shadow {
    public int n() {
        return Integer.valueOf("1").intValue();
    }
}
