package cases.ref22_static_field_side_effect;
public class Main {
    static int SF = 10;
    static Main sideEffect() {
        System.out.println("side-effect");
        return null;
    }
    @SuppressWarnings("static-access")
    public static void main(String[] args) {
        System.out.println(sideEffect().SF);
    }
}
