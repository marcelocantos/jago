package cases.ref04_array_cov_assign;
public class Main {
    static Object[] widen(String[] s) { Object[] o = s; return o; }
    public static void main(String[] args) { System.out.println(widen(new String[]{"a"}).length); }
}
