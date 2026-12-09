package rev.r3;

import java.lang.ModuleLayer;
import java.util.Locale;
import java.util.function.Function;
import java.util.ResourceBundle;
import java.util.ServiceLoader;


/** The catalog's only: lists. Other overloads of the same name must stay open. */
public class Overloads {
    public Object loadOne() {
        return ServiceLoader.load(Marker.class);
    }

    public Object loadWithLoader(ClassLoader loader) {
        return ServiceLoader.load(Marker.class, loader);
    }

    public Object loadLayer(ModuleLayer layer) {
        return ServiceLoader.load(layer, Marker.class);
    }

    public Object loadInstalled() {
        return ServiceLoader.loadInstalled(Marker.class);
    }

    public Function<Class<?>, ServiceLoader<?>> loadRef() {
        return ServiceLoader::load;
    }

    public Class<?> forNameOne() throws Exception {
        return Class.forName("java.lang.String");
    }

    public Class<?> forNameLoader(ClassLoader loader) throws Exception {
        return Class.forName("java.lang.String", true, loader);
    }

    public Class<?> forNameModule(Module module) throws Exception {
        return Class.forName(module, "java.lang.String");
    }

    public interface NamedLoad {
        Class<?> load(String name) throws ClassNotFoundException;
    }

    public NamedLoad forNameRef() {
        return Class::forName;
    }

    public ResourceBundle bundleOne() {
        return ResourceBundle.getBundle("rev.r3.Messages");
    }

    public ResourceBundle bundleLocale(Locale locale) {
        return ResourceBundle.getBundle("rev.r3.Messages", locale);
    }

    public ResourceBundle bundleControl(ResourceBundle.Control control) {
        return ResourceBundle.getBundle("rev.r3.Messages", control);
    }

    public ResourceBundle bundleModule(Module module) {
        return ResourceBundle.getBundle("rev.r3.Messages", module);
    }

    public ResourceBundle bundleLoader(Locale locale, ClassLoader loader) {
        return ResourceBundle.getBundle("rev.r3.Messages", locale, loader);
    }

    public ResourceBundle bundleLocaleModule(Locale locale, Module module) {
        return ResourceBundle.getBundle("rev.r3.Messages", locale, module);
    }

    public ResourceBundle bundleAll(Locale locale, ClassLoader loader, ResourceBundle.Control control) {
        return ResourceBundle.getBundle("rev.r3.Messages", locale, loader, control);
    }

    /** Protected newBundle loads the bundle class by name. */
    public static class MyControl extends ResourceBundle.Control {
        public ResourceBundle byName(ClassLoader loader) throws Exception {
            return newBundle("rev.r3.Messages", Locale.ROOT, "java.class", loader, false);
        }

        public ResourceBundle viaSuper(ClassLoader loader) throws Exception {
            return super.newBundle("rev.r3.Messages", Locale.ROOT, "java.class", loader, false);
        }
    }

    public ResourceBundle.Control stockControl() {
        return ResourceBundle.Control.getControl(ResourceBundle.Control.FORMAT_CLASS);
    }
}
