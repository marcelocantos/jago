package rev.r3;

/** java.lang.Class methods that are not on the enumerated primitive list. */
public class ClassProbes {
    public Class<?> nestHost(Class<?> type) {
        return type.getNestHost();
    }

    public Class<?>[] permitted(Class<?> type) {
        return type.getPermittedSubclasses();
    }

    public java.lang.reflect.Method enclosing(Class<?> type) {
        return type.getEnclosingMethod();
    }

    public Class<?> arrayType(Class<?> type) {
        return type.arrayType();
    }

    public Object cast(Class<?> type, Object value) {
        return type.cast(value);
    }

    public Class<?>[] classes(Class<?> type) {
        return type.getClasses();
    }

    public Class<?>[] declared(Class<?> type) {
        return type.getDeclaredClasses();
    }

    public Class<?>[] interfaces(Class<?> type) {
        return type.getInterfaces();
    }

    public Class<?> superclass(Class<?> type) {
        return type.getSuperclass();
    }

    public Module module(Class<?> type) {
        return type.getModule();
    }

    public ClassLoader loader(Class<?> type) {
        return type.getClassLoader();
    }

    public Object domain(Class<?> type) {
        return type.getProtectionDomain();
    }

    public boolean assertions(Class<?> type) {
        return type.desiredAssertionStatus();
    }

    /** Listed, so this class is visibly swept. */
    public java.lang.reflect.Method listed(Class<?> type) throws Exception {
        return type.getMethod("length");
    }
}
