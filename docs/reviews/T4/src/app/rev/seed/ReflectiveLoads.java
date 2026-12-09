package rev.seed;

import java.io.ByteArrayInputStream;
import java.io.ObjectInputStream;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandleProxies;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Proxy;
import java.util.ServiceLoader;

// Reflective and dynamic-primitive seeds chosen independently of the
// maker's testdata (which uses Class.forName on a parameter, on a
// string literal, and on a ternary of two literals).
public class ReflectiveLoads {
    public interface NamedLoad {
        Class<?> load(String name) throws ClassNotFoundException;
    }

    static final String INLINED = "java.util.ArrayList";
    static final String CLINIT;
    static {
        CLINIT = "java.util.HashMap";
    }
    private String held = "java.lang.String";

    public Class<?> concatenated(String part) throws Exception {
        return Class.forName("rev.seed." + part);
    }

    public Class<?> foldedConcat() throws Exception {
        return Class.forName("rev." + "seed.Folded");
    }

    public Class<?> fromLocalReassigned(String name) throws Exception {
        String n = "java.lang.String";
        n = name;
        return Class.forName(n);
    }

    public Class<?> fromLocalOnce() throws Exception {
        String n = "rev.seed.FromLocalOnce";
        return Class.forName(n);
    }

    public Class<?> fromField(String name) throws Exception {
        held = name;
        return Class.forName(held);
    }

    public Class<?> ternary(boolean flag) throws Exception {
        return Class.forName(flag ? "java.lang.String" : "java.lang.Integer");
    }

    public Class<?> switched(int n, String name) throws Exception {
        return Class.forName(switch (n) {
            case 0 -> "java.lang.String";
            default -> name;
        });
    }

    public Class<?> threeArg(ClassLoader loader) throws Exception {
        return Class.forName("java.lang.String", true, loader);
    }

    public Class<?> wrapped(String ignored) throws Exception {
        return Class.forName(new String("java.lang.String"));
    }

    public Class<?> inlined() throws Exception {
        return Class.forName(INLINED);
    }

    public Class<?> clinit() throws Exception {
        return Class.forName(CLINIT);
    }

    public Class<?> printThenLoad(String name) throws Exception {
        System.out.println("java.lang.String");
        return Class.forName(name);
    }

    public Class<?> concatThenFixed(String part) throws Exception {
        Class.forName("rev.seed." + part);
        return Class.forName("java.lang.Integer");
    }

    public NamedLoad forNameRef() {
        return Class::forName;
    }

    public NamedLoad forNameLambda() {
        return n -> Class.forName(n);
    }

    public Class<?> lookupFindClass(String name) throws Exception {
        return MethodHandles.lookup().findClass(name);
    }

    public MethodHandle virtualDynamic(String methodName) throws Exception {
        return MethodHandles.lookup().findVirtual(
                String.class, methodName, MethodType.methodType(int.class));
    }

    public MethodHandle virtualFixed() throws Exception {
        return MethodHandles.lookup().findVirtual(
                String.class, "length", MethodType.methodType(int.class));
    }

    public int invokeExact() throws Throwable {
        MethodHandle mh = MethodHandles.lookup().findVirtual(
                String.class, "length", MethodType.methodType(int.class));
        return (int) mh.invokeExact("hi");
    }

    public static void noop() {}

    public Runnable handleProxy() throws Exception {
        MethodHandle run = MethodHandles.lookup().findStatic(
                ReflectiveLoads.class, "noop", MethodType.methodType(void.class));
        return MethodHandleProxies.asInterfaceInstance(Runnable.class, run);
    }

    public Object services(ClassLoader loader) {
        ServiceLoader.load(Marker.class);
        return ServiceLoader.load(Marker.class, loader);
    }

    public Object proxy(ClassLoader loader) {
        return Proxy.newProxyInstance(loader, new Class<?>[] {Runnable.class}, (p, m, a) -> null);
    }

    public java.lang.reflect.Method valueOfPick(boolean boxed) throws Exception {
        Class<?>[] types = boxed ? new Class<?>[] {Object.class} : new Class<?>[] {int.class};
        return String.class.getMethod("valueOf", types);
    }

    public java.lang.reflect.Method declaredDynamic(String name) throws Exception {
        return String.class.getDeclaredMethod(name);
    }

    public java.net.URL resourceDynamic(String name) {
        return String.class.getResource(name);
    }

    public java.net.URL resourceFixed() {
        return String.class.getResource("java/lang/String.class");
    }

    public void deserialise(byte[] bytes) throws Exception {
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(bytes))) {
            in.readObject();
        }
    }

    public void script(String code) throws Exception {
        new javax.script.ScriptEngineManager().getEngineByName("js").eval(code);
    }

    public void nativeLib() {
        System.loadLibrary("no-such-review");
    }

    public ClassLoader urls() {
        return new java.net.URLClassLoader(new java.net.URL[0]);
    }

    public Class<?> externalLoad(SubLoader loader, String name) throws Exception {
        return loader.loadClass(name);
    }
}
