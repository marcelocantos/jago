package cases.ref11_unmodelled_io_file;
import java.io.File;
public class Main {
    public static void main(String[] args) {
        File f = new File("/tmp");
        System.out.println(f.getName());
    }
}
