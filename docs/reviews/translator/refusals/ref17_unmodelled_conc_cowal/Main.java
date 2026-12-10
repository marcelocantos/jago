package cases.ref17_unmodelled_conc_cowal;
import java.util.concurrent.CopyOnWriteArrayList;
public class Main {
    public static void main(String[] args) {
        CopyOnWriteArrayList<String> l = new CopyOnWriteArrayList<>();
        l.add("a");
        System.out.println(l.size());
    }
}
