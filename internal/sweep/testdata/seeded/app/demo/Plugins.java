package demo;

import org.springframework.context.annotation.Conditional;
import org.springframework.stereotype.Service;
import org.springframework.util.Assert;
import org.springframework.util.StringUtils;

@Service
@Conditional(OnFlag.class)
public class Plugins {
    // Seed 1: a reflective load whose class name is not a constant.
    public Object load(String className) throws Exception {
        Assert.notNull(className, "className");
        return Class.forName(className).getDeclaredConstructor().newInstance();
    }

    // A load whose name is a constant: resolved statically.
    public Class<?> fixed() throws Exception {
        return Class.forName("java.util.ArrayList");
    }

    // The name is held in a local variable on the way: still a constant.
    public Class<?> heldInLocal() throws Exception {
        String name = "java.util.ArrayList";
        return Class.forName(name);
    }

    // The receiver is a class constant held in a local variable.
    public java.lang.reflect.Field[] fieldsOfLocal() {
        Class<?> type = java.util.ArrayList.class;
        return type.getDeclaredFields();
    }

    // A local that a branch may have changed: not a constant.
    public Class<?> heldAcrossBranch(boolean b) throws Exception {
        String name = "java.util.ArrayList";
        if (b) {
            name = "java.util.LinkedList";
        }
        return Class.forName(name);
    }

    // The same call on either side of a join: not a constant.
    public Class<?> either(boolean b) throws Exception {
        return Class.forName(b ? "java.util.ArrayList" : "java.util.LinkedList");
    }

    // Seed 3: a framework call no pack models.
    public boolean named(String s) {
        return StringUtils.hasText(s);
    }

    // A constant name with a caller-supplied loader: the loader decides.
    public Class<?> withLoader(ClassLoader loader) throws Exception {
        return Class.forName("java.util.ArrayList", false, loader);
    }

    // A method reference to a primitive: the name arrives later.
    public java.util.concurrent.Callable<Class<?>> deferred(String name) {
        java.util.function.Function<String, Class<?>> f = Plugins::load2;
        return () -> f.apply(name);
    }

    static Class<?> load2(String n) {
        try {
            return java.util.Optional.of(n).map(Plugins::unchecked).get();
        } catch (RuntimeException e) {
            return null;
        }
    }

    static Class<?> unchecked(String n) {
        java.util.function.Function<String, Object> raw = Plugins::quiet;
        return (Class<?>) raw.apply(n);
    }

    static Object quiet(String n) {
        return null;
    }

    public java.util.concurrent.Callable<Class<?>> reference() {
        ThrowingLoader l = Class::forName;
        return () -> l.load("x");
    }

    interface ThrowingLoader {
        Class<?> load(String name) throws ClassNotFoundException;
    }

    // A reflective lookup whose parameter types are not constants.
    public Object lookup(Class<?>[] types) throws Exception {
        return String.class.getMethod("valueOf", types);
    }
}
