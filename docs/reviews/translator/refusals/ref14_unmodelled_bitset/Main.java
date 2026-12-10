package cases.ref14_unmodelled_bitset;
import java.util.BitSet;
public class Main {
    public static void main(String[] args) {
        BitSet bs = new BitSet();
        bs.set(3);
        System.out.println(bs.cardinality());
    }
}
