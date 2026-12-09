package rev.r3;

import java.net.URL;
import java.net.URLClassLoader;
import javax.management.loading.MLet;

/** Subclasses of ClassLoader, calls through super, and a JDK subclass. */
public class Loaders {
    public static class Sub extends ClassLoader {
        public Class<?> inherited(String name) throws Exception {
            return loadClass(name);
        }

        public Class<?> viaSuper(String name) throws Exception {
            return super.loadClass(name);
        }

        public URL viaSuperResource(String name) {
            return super.findResource(name);
        }

        public Class<?> defined(byte[] bytes) {
            return super.defineClass("rev.r3.Generated", bytes, 0, bytes.length);
        }
    }

    public static class SubURL extends URLClassLoader {
        public SubURL() {
            super(new URL[0]);
        }

        public Class<?> viaSuper(String name) throws Exception {
            return super.loadClass(name);
        }

        /** Invokevirtual on this class. The direct superclass is URLClassLoader, not ClassLoader. */
        public Class<?> inherited(String name) throws Exception {
            return loadClass(name);
        }

        public URL[] urls() {
            return getURLs();
        }
    }

    /** Two user classes deep. The walk has to pass through Sub to reach ClassLoader. */
    public static class Sub2 extends Sub {
        public Class<?> inherited(String name) throws Exception {
            return loadClass(name);
        }
    }

    public Class<?> onParameter(ClassLoader loader, String name) throws Exception {
        return loader.loadClass(name);
    }

    public Class<?> onURL(URLClassLoader loader, String name) throws Exception {
        return loader.loadClass(name);
    }

    /** MLet extends URLClassLoader and is not one of the two hardcoded JDK loaders. */
    public Class<?> onMLet(MLet loader, String name) throws Exception {
        return loader.loadClass(name);
    }

    /** The same object, seen as ClassLoader. The owner in the bytecode is ClassLoader. */
    public Class<?> onMLetAsLoader(MLet loader, String name) throws Exception {
        ClassLoader asLoader = loader;
        return asLoader.loadClass(name);
    }
}
