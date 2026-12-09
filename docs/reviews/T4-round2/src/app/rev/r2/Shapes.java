package rev.r2;

import java.util.concurrent.Callable;
import java.util.function.Supplier;

public class Shapes {
    static {
        try {
            Class.forName("java.lang.InheritableThreadLocal");
        } catch (ClassNotFoundException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    public class Inner {
        public Class<?> load(String name) throws ClassNotFoundException {
            return Class.forName(name);
        }
    }

    public static class Nested {
        public Class<?> load() throws ClassNotFoundException {
            return Class.forName("java.lang.StrictMath");
        }
    }

    public Class<?> anon(String name) throws Exception {
        Callable<Class<?>> call = new Callable<Class<?>>() {
            @Override
            public Class<?> call() throws Exception {
                return Class.forName(name);
            }
        };
        return call.call();
    }

    public Supplier<Supplier<Class<?>>> nestedLambda(String name) {
        return () -> () -> {
            try {
                return Class.forName(name);
            } catch (ClassNotFoundException e) {
                throw new IllegalStateException(e);
            }
        };
    }

    public interface Named {
        Class<?> load(String name) throws ClassNotFoundException;
    }

    public Named ref() {
        return Class::forName;
    }
}
