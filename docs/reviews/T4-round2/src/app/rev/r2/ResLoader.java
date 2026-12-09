package rev.r2;

import java.io.IOException;
import java.net.URL;
import java.util.Enumeration;

public class ResLoader extends ClassLoader {
    public URL findIt(String name) {
        return findResource(name);
    }

    public Enumeration<URL> findThem(String name) throws IOException {
        return findResources(name);
    }

    public Class<?> define(byte[] b) {
        return defineClass("rev.r2.Generated", b, 0, b.length);
    }

    public Class<?> load(String name) throws ClassNotFoundException {
        return loadClass(name);
    }

    public Class<?> loadedFixed() {
        return findLoadedClass("java.lang.String");
    }
}
