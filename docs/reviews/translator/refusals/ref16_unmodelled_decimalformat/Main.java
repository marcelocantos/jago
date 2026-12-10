package cases.ref16_unmodelled_decimalformat;
import java.text.DecimalFormat;
public class Main {
    public static void main(String[] args) {
        System.out.println(new DecimalFormat("#.##").format(1.234));
    }
}
