package rev.lib;

public class Orphan {
    public static Class<?> hidden(String name) throws Exception {
        return Class.forName("rev.lib." + name);
    }
}
