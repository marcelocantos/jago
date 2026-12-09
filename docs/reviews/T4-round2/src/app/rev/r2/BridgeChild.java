package rev.r2;

public class BridgeChild extends GenericBase<String> {
    @Override
    public Class<?> load(String name) throws ClassNotFoundException {
        return Class.forName(name);
    }
}
