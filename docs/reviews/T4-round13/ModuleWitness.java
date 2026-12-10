package modular;
public class ModuleWitness {
    public static void main(String[] args) {
        System.out.println("MODULE "+java.util.Arrays.toString(ModuleWitness.class.getModule().getDeclaredAnnotations()));
    }
}
