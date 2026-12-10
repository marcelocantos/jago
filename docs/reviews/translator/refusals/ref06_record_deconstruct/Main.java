package cases.ref06_record_deconstruct;
public class Main {
    record Pt(int x, int y) {}
    static int sum(Object o) {
        if (o instanceof Pt(int x, int y)) return x + y;
        return 0;
    }
    public static void main(String[] args) { System.out.println(sum(new Pt(1, 2))); }
}
