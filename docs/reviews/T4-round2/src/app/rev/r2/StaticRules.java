package rev.r2;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.RecordComponent;
import java.net.URL;
import java.util.Enumeration;
import java.util.Locale;
import java.util.ResourceBundle;
import java.util.ServiceLoader;
import rev.r2lib.OtherNames;

// One constant case and several non-constant cases for each static rule
// that packs/catalog.yaml still resolves.
public class StaticRules {
    public static class Holder {
        public int n;
        public String s;
    }

    static final String OWN;
    static {
        OWN = "java.lang.Void";
    }

    public static String id(String s) {
        return s;
    }

    public static Class<?> idClass(Class<?> c) {
        return c;
    }

    public Class<?> forNameFixed() throws Exception {
        return Class.forName("java.lang.String");
    }

    public Class<?> forNameOneBranch(boolean flag, String name) throws Exception {
        String n = flag ? "java.lang.String" : name;
        return Class.forName(n);
    }

    public Class<?> forNameTernaryConsts(boolean flag) throws Exception {
        return Class.forName(flag ? "java.lang.String" : "java.lang.Integer");
    }

    public Class<?> forNameOtherField() throws Exception {
        return Class.forName(OtherNames.NOT_FOLDED);
    }

    public Class<?> forNameInlinedOther() throws Exception {
        return Class.forName(OtherNames.COMPILE_TIME);
    }

    public Class<?> forNameOwnField() throws Exception {
        return Class.forName(OWN);
    }

    public Class<?> forNameFoldedArg() throws Exception {
        return Class.forName("java.lang." + "Double");
    }

    public Class<?> forNameFoldedNearby(String name) throws Exception {
        String unused = "java.lang." + "String";
        if (unused == null) {
            throw new IllegalStateException(name);
        }
        return Class.forName(name);
    }

    public Class<?> forNamePartial(String name) throws Exception {
        return Class.forName("java.lang." + name);
    }

    public Class<?> forNameNoOpConst() throws Exception {
        return Class.forName(id("java.lang.String"));
    }

    public Class<?> forNameCastDynamic(Object name) throws Exception {
        return Class.forName((String) name);
    }

    public Class<?> forNameCastLiteral() throws Exception {
        return Class.forName((String) (Object) "java.lang.String");
    }

    public Class<?> forNameWrapped() throws Exception {
        return Class.forName(new String("java.lang.String"));
    }

    public Class<?> forNameModule(Module module) throws Exception {
        return Class.forName(module, "java.lang.String");
    }

    public Class<?> forNameBranchCalls(boolean flag, String name) throws Exception {
        if (flag) {
            return Class.forName("java.lang.String");
        }
        return Class.forName(name);
    }

    public Field fieldFixed() throws Exception {
        return Holder.class.getField("n");
    }

    public Field declaredFixed() throws Exception {
        return Holder.class.getDeclaredField("s");
    }

    public Field fieldOneBranch(boolean flag, String name) throws Exception {
        return Holder.class.getDeclaredField(flag ? "n" : name);
    }

    public Field fieldDynamicClass(Class<?> type) throws Exception {
        return type.getField("n");
    }

    public Field fieldNoOp() throws Exception {
        return Holder.class.getField(id("n"));
    }

    public Field fieldOther() throws Exception {
        return Holder.class.getDeclaredField(OtherNames.NOT_FOLDED);
    }

    public Field fieldWrapped() throws Exception {
        return Holder.class.getField(new String("n"));
    }

    public Field fieldCastLiteral() throws Exception {
        return Holder.class.getField((String) (Object) "n");
    }

    public Method[] methodsFixed() {
        return Holder.class.getMethods();
    }

    public Method[] methodsDynamic(Class<?> type) {
        return type.getMethods();
    }

    public Method[] methodsOneBranch(boolean flag) {
        return (flag ? Holder.class : String.class).getMethods();
    }

    public Field[] fieldsFixed() {
        return Holder.class.getFields();
    }

    public Field[] declaredFieldsDynamic(Class<?> type) {
        return type.getDeclaredFields();
    }

    public Constructor<?>[] ctorsFixed() {
        return Holder.class.getConstructors();
    }

    public Constructor<?>[] ctorsDynamic(Class<?> type) {
        return type.getDeclaredConstructors();
    }

    public RecordComponent[] recordsFixed() {
        return Point.class.getRecordComponents();
    }

    public RecordComponent[] recordsDynamic(Class<?> type) {
        return type.getRecordComponents();
    }

    public MethodHandle getterFixed() throws Exception {
        return MethodHandles.lookup().findGetter(Holder.class, "n", int.class);
    }

    public MethodHandle setterFixed() throws Exception {
        return MethodHandles.lookup().findSetter(Holder.class, "n", int.class);
    }

    public VarHandle varFixed() throws Exception {
        return MethodHandles.lookup().findVarHandle(Holder.class, "n", int.class);
    }

    public MethodHandle getterDynamicName(String name) throws Exception {
        return MethodHandles.lookup().findGetter(Holder.class, name, int.class);
    }

    public MethodHandle getterOneBranch(boolean flag, String name) throws Exception {
        return MethodHandles.lookup().findGetter(Holder.class, flag ? "n" : name, int.class);
    }

    public MethodHandle getterDynamicType(Class<?> type) throws Exception {
        return MethodHandles.lookup().findGetter(Holder.class, "n", type);
    }

    public MethodHandle getterNoOp() throws Exception {
        return MethodHandles.lookup().findGetter(Holder.class, id("n"), int.class);
    }

    public MethodHandle getterWrapped() throws Exception {
        return MethodHandles.lookup().findGetter(Holder.class, new String("n"), int.class);
    }

    public Object loadFixed() {
        return ServiceLoader.load(Marker.class);
    }

    public Object loadOneBranch(boolean flag) {
        Class<?> service = flag ? Marker.class : Runnable.class;
        return ServiceLoader.load(service);
    }

    public Object loadDynamic(Class<?> service) {
        return ServiceLoader.load(service);
    }

    public Object loadNoOp() {
        return ServiceLoader.load(idClass(Marker.class));
    }

    public Object loadWithLoader(ClassLoader loader) {
        return ServiceLoader.load(Marker.class, loader);
    }

    public Object loadLayer(ModuleLayer layer) {
        return ServiceLoader.load(layer, Marker.class);
    }

    public URL resourceFixed() {
        return String.class.getResource("java/lang/String.class");
    }

    public URL resourceDynamic(String name) {
        return String.class.getResource(name);
    }

    public URL resourceOneBranch(boolean flag, String name) {
        return String.class.getResource(flag ? "a.txt" : name);
    }

    public URL resourceDynamicClass(Class<?> type) {
        return type.getResource("fixed.txt");
    }

    public URL resourceWrapped(Class<?> type) {
        return type.getResource(new String("fixed.txt"));
    }

    public URL resourceLoader(ClassLoader loader) {
        return loader.getResource("META-INF/rev-r2.txt");
    }

    public java.io.InputStream resourceStreamLoader(ClassLoader loader) {
        return loader.getResourceAsStream("fixed.txt");
    }

    public Enumeration<URL> resourcesLoader(ClassLoader loader) throws java.io.IOException {
        return loader.getResources("META-INF/services/rev.r2.Marker");
    }

    public URL resourceSystem() {
        return ClassLoader.getSystemResource("META-INF/rev-r2.txt");
    }

    public java.io.InputStream resourceSystemStream() {
        return ClassLoader.getSystemResourceAsStream("META-INF/rev-r2.txt");
    }

    public ResourceBundle bundleFixed() {
        return ResourceBundle.getBundle("rev.r2.Messages");
    }

    public ResourceBundle bundleDynamic(String name) {
        return ResourceBundle.getBundle(name);
    }

    public ResourceBundle bundleOneBranch(boolean flag, String name) {
        return ResourceBundle.getBundle(flag ? "rev.r2.Messages" : name);
    }

    public ResourceBundle bundleLocale(Locale locale) {
        return ResourceBundle.getBundle("rev.r2.Messages", locale);
    }

    public ResourceBundle bundleControl(ResourceBundle.Control control) {
        return ResourceBundle.getBundle("rev.r2.Messages", control);
    }

    public ResourceBundle bundleModule(Module module) {
        return ResourceBundle.getBundle("rev.r2.Messages", module);
    }

    public ResourceBundle bundleLoader(ClassLoader loader) {
        return ResourceBundle.getBundle("rev.r2.Messages", Locale.ROOT, loader);
    }

    public ResourceBundle bundleNoOp() {
        return ResourceBundle.getBundle(id("rev.r2.Messages"));
    }

    public Method methodAllConstant() throws Exception {
        return String.class.getMethod("length");
    }

    public Constructor<?> ctorAllConstant() throws Exception {
        return String.class.getConstructor();
    }

    public MethodHandle virtualAllConstant() throws Exception {
        return MethodHandles.lookup().findVirtual(
                String.class, "length", java.lang.invoke.MethodType.methodType(int.class));
    }
}
