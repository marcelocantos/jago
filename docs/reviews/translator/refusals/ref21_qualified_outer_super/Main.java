package cases.ref21_qualified_outer_super;
public class Main {
    static class Base {
        String id() { return "Base"; }
    }
    static class Outer extends Base {
        @Override String id() { return "Outer"; }
        class Inner {
            String callOuterSuper() { return Outer.super.id(); }
        }
    }
    public static void main(String[] args) {
        System.out.println(new Outer().new Inner().callOuterSuper());
    }
}
