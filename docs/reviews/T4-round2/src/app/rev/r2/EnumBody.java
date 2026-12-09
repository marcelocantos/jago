package rev.r2;

public enum EnumBody {
    ONE {
        @Override
        Class<?> load() {
            try {
                return Class.forName("java.lang.Enum");
            } catch (ClassNotFoundException e) {
                throw new IllegalStateException(e);
            }
        }
    };

    abstract Class<?> load();
}
