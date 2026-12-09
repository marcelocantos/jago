package rev.seed;

// A ClassLoader subclass. loadClass is overridden so the call site's
// owner is this class, not ClassLoader. findClass and findSystemClass
// are not overridden.
public class SubLoader extends ClassLoader {
    @Override
    public Class<?> loadClass(String name) throws ClassNotFoundException {
        return super.loadClass(name);
    }

    public Class<?> throughOverride(String name) throws Exception {
        return loadClass(name);
    }

    public Class<?> findByName(String name) throws Exception {
        return findClass(name);
    }

    public Class<?> findSystem(String name) throws Exception {
        return findSystemClass(name);
    }

    public Class<?> define(byte[] bytes) {
        return defineClass("rev.seed.Generated", bytes, 0, bytes.length);
    }
}
