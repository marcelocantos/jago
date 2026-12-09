package rev.r2;

public class GenericBase<T> {
    public Class<?> load(T name) throws ClassNotFoundException {
        return Class.forName(String.valueOf(name));
    }
}
