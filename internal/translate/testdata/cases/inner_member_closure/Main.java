package cases.inner_member_closure;

// A member (non-static) class built with new from the enclosing class,
// as PetClinic's JdbcVisitRepositoryImpl builds its row mapper. javac
// gives the class's constructor the enclosing instance as a first
// parameter in the bytecode, so a closure analysis that reads bytecode
// names it <init>(LMain;)V while the source says <init>(). The
// translator must treat both as the same method.
public class Main {
    int base = 10;

    class Doubler {
        int apply(int x) { return (x + base) * 2; }
    }

    class Nested {
        class Deep {
            int apply(int x) { return x + base + 1; }
        }
    }

    int run() {
        Doubler d = new Doubler();
        Nested.Deep deep = new Nested().new Deep();
        return d.apply(3) + deep.apply(1);
    }

    public static void main(String[] args) {
        System.out.println(new Main().run());
    }
}
