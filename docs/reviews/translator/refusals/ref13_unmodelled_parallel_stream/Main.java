package cases.ref13_unmodelled_parallel_stream;
import java.util.List;
public class Main {
    public static void main(String[] args) {
        System.out.println(List.of(1, 2, 3).parallelStream().count());
    }
}
