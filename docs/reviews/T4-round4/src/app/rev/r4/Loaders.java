package rev.r4;

import java.net.URL;
import java.net.URLClassLoader;
import java.security.SecureClassLoader;
import javax.management.loading.MLet;
import javax.management.loading.PrivateMLet;

/**
 * Subclasses of the JDK loaders the catalog aliases to ClassLoader.
 * inherited() is invokevirtual on the user class. viaSuper() is
 * invokespecial on the JDK class.
 */
@SuppressWarnings("deprecation")
public class Loaders {
    public static class SubSecure extends SecureClassLoader {
        public Class<?> inherited(String name) throws ClassNotFoundException {
            return loadClass(name);
        }

        public Class<?> viaSuper(String name) throws ClassNotFoundException {
            return super.loadClass(name);
        }

        public ClassLoader parent() {
            return getParent();
        }
    }

    public static class Mid extends URLClassLoader {
        public Mid() {
            super(new URL[0]);
        }
    }

    /** The direct superclass is a user class, whose superclass is URLClassLoader. */
    public static class SubMid extends Mid {
        public Class<?> inherited(String name) throws ClassNotFoundException {
            return loadClass(name);
        }

        public URL[] urls() {
            return getURLs();
        }
    }

    public static class SubPrivate extends PrivateMLet {
        public SubPrivate() {
            super(new URL[0], false);
        }

        public Class<?> inherited(String name) throws ClassNotFoundException {
            return loadClass(name);
        }
    }

    public Class<?> onSecure(SecureClassLoader loader, String name) throws ClassNotFoundException {
        return loader.loadClass(name);
    }

    public Class<?> onMLet(MLet loader, String name) throws ClassNotFoundException {
        return loader.loadClass(name);
    }

    public Class<?> onPrivate(PrivateMLet loader, String name) throws ClassNotFoundException {
        return loader.loadClass(name);
    }
}
