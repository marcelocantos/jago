package cases.ref07_switch_deconstruct;
public class Main {
    record Pt(int x, int y) {}
    static int sum(Object o) {
        return switch (o) {
            case Pt(int x, int y) -> x + y;
            default -> 0;
        };
    }
    public static void main(String[] args) { System.out.println(sum(new Pt(1, 2))); }
}
