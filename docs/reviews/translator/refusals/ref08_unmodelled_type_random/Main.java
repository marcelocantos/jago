package cases.ref08_unmodelled_type_random;
import java.util.Random;
public class Main {
    public static void main(String[] args) {
        Random r = new Random(1);
        System.out.println(r.nextInt(10));
    }
}
