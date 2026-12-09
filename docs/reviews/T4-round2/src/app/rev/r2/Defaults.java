package rev.r2;

public interface Defaults {
    default Class<?> load(String name) throws ClassNotFoundException {
        return Class.forName(name);
    }
}
