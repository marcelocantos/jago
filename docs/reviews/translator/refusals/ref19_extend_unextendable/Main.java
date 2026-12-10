package cases.ref19_extend_unextendable;
import java.util.ArrayList;
public class Main {
    static class MyList extends ArrayList<String> {}
    public static void main(String[] args) { System.out.println(new MyList().size()); }
}
