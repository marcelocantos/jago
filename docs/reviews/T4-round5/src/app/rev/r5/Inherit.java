package rev.r5;

import java.net.URL;
import java.net.URLClassLoader;
import javax.naming.Context;
import javax.naming.NamingException;

/**
 * Inherited JDK members. Javac names an owner; the crafted classes in
 * emit.go name the kept subtype instead. Both shapes are swept.
 */
public class Inherit {
    public static class SubThread extends Thread {
        public ClassLoader onThis() {
            return getContextClassLoader();
        }

        public void setOnThis(ClassLoader loader) {
            setContextClassLoader(loader);
        }

        public ClassLoader viaSuper() {
            return super.getContextClassLoader();
        }
    }

    public ClassLoader onSub(SubThread thread) {
        return thread.getContextClassLoader();
    }

    public static class SubLoader extends ClassLoader {
        public Class<?> onThis(String name) throws ClassNotFoundException {
            return loadClass(name);
        }

        public Class<?> viaSuper(String name) throws ClassNotFoundException {
            return super.loadClass(name);
        }
    }

    public Class<?> onLoader(SubLoader loader, String name) throws ClassNotFoundException {
        return loader.loadClass(name);
    }

    public static class SubURL extends URLClassLoader {
        public SubURL(URL[] urls) {
            super(urls);
        }

        public Class<?> onThis(String name) throws ClassNotFoundException {
            return loadClass(name);
        }
    }

    /** A kept interface whose method is declared by a JDK interface. */
    public interface Mine extends Context {}

    public Object naming(Mine mine) throws NamingException {
        return mine.lookup("x");
    }
}
