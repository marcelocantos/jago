package rev.r2;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;

// Calls that are not in packs/catalog.yaml, next to calls that are.
public class MissingPrims {
    public MethodType descriptor(ClassLoader loader) {
        return MethodType.fromMethodDescriptorString("(Ljava/lang/String;)V", loader);
    }

    public MethodHandle unreflectGet(Field field) throws Exception {
        return MethodHandles.lookup().unreflectGetter(field);
    }

    public MethodHandle unreflectSet(Field field) throws Exception {
        return MethodHandles.lookup().unreflectSetter(field);
    }

    public MethodHandle unreflectCtor(Constructor<?> ctor) throws Exception {
        return MethodHandles.lookup().unreflectConstructor(ctor);
    }

    public MethodHandle unreflectMethod(java.lang.reflect.Method method) throws Exception {
        return MethodHandles.lookup().unreflect(method);
    }

    public Object beans(ClassLoader loader) throws Exception {
        return java.beans.Beans.instantiate(loader, "rev.r2.Marker");
    }

    public java.io.InputStream moduleResource(Module module) throws Exception {
        return module.getResourceAsStream("rev/r2/Marker.class");
    }

    public MethodHandles.Lookup hidden(byte[] bytes) throws Exception {
        return MethodHandles.lookup().defineHiddenClassWithClassData(bytes, "data", false);
    }

    public MethodHandles.Lookup hiddenListed(byte[] bytes) throws Exception {
        return MethodHandles.lookup().defineHiddenClass(bytes, false);
    }
}
