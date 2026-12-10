package cases.ref12_unmodelled_nio_path;
import java.nio.file.Path;
public class Main {
    public static void main(String[] args) {
        System.out.println(Path.of("/tmp").getFileName());
    }
}
