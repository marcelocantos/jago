package rev.r6;

import java.io.FilterInputStream;
import java.io.InputStream;
import java.util.Iterator;
import javax.naming.NamingException;
import org.springframework.core.io.Resource;
import org.springframework.util.R6Fw;
import org.springframework.validation.Validator;

/**
 * Javac's owner for an inherited member. Each method is one case.
 * Crafted class files in emit.go name the kept type on purpose.
 */
public class Attrib {
    /** Kept, then kept, then Thread. */
    public static class MidThread extends LibThread {}

    public static class SubThread extends MidThread {
        public ClassLoader onTwoKept() {
            return getContextClassLoader();
        }
    }

    /** Kept app class whose superclass is a kept library class. */
    public static class OnLib extends LibThread {
        public ClassLoader onLib() {
            return getContextClassLoader();
        }

        public void setOnLib(ClassLoader loader) {
            setContextClassLoader(loader);
        }
    }

    /** Kept, then kept library, then framework, then Thread. */
    public static class OnChain extends LibFwThread {
        public ClassLoader onChain() {
            return getContextClassLoader();
        }
    }

    /** The kept class declares the method. super must still name Thread. */
    public static class BothThread extends Thread {
        @Override
        public ClassLoader getContextClassLoader() {
            return super.getContextClassLoader();
        }

        public ClassLoader virt() {
            return getContextClassLoader();
        }
    }

    /** Two kept subclasses. loadClass is ClassLoader's. */
    public static class MidLoader extends ClassLoader {}

    public static class SubLoader extends MidLoader {
        public Class<?> onTwoKept(String name) throws ClassNotFoundException {
            return loadClass(name);
        }
    }

    /** Kept app class, kept library class, ClassLoader. */
    public static class OnLibLoader extends LibLoader {
        public Class<?> onLib(String name) throws ClassNotFoundException {
            return loadClass(name);
        }
    }

    /** Kept class declares loadClass. super must still name ClassLoader. */
    public static class BothLoader extends ClassLoader {
        @Override
        public Class<?> loadClass(String name) throws ClassNotFoundException {
            return super.loadClass(name);
        }

        public Class<?> virt(String name) throws ClassNotFoundException {
            return loadClass(name);
        }
    }

    /** Abstract kept class. The method stays ClassLoader's. */
    public abstract static class AbsLoader extends ClassLoader {
        public Class<?> onAbs(String name) throws ClassNotFoundException {
            return loadClass(name);
        }
    }

    /** Two kept interfaces. lookup is Context's. */
    public interface MidCtx extends javax.naming.Context {}

    public interface SubCtx extends MidCtx {}

    public Object onTwoIfaces(SubCtx ctx) throws NamingException {
        return ctx.lookup("x");
    }

    /** Kept app interface, kept library interface, Context. */
    public interface OnLibCtx extends LibCtx {}

    public Object onLibIface(OnLibCtx ctx) throws NamingException {
        return ctx.lookup("x");
    }

    /** The kept interface redeclares lookup. It is abstract only there. */
    public interface AbsCtx extends javax.naming.Context {
        @Override
        Object lookup(String name) throws NamingException;
    }

    public Object onAbsIface(AbsCtx ctx) throws NamingException {
        return ctx.lookup("x");
    }

    /** JDK interface default, through a kept interface. */
    public interface IterIface extends Iterator<String> {}

    public void jdkDefaultIface(IterIface it) {
        it.forEachRemaining(null);
    }

    /** Same default, through two kept interfaces. */
    public interface MidIter extends Iterator<String> {}

    public interface SubIter extends MidIter {}

    public void jdkDefaultTwo(SubIter it) {
        it.forEachRemaining(null);
    }

    /** Same default, through an abstract class that does not redeclare it. */
    public abstract static class IterClass implements Iterator<String> {
        public void jdkDefaultClass() {
            forEachRemaining(null);
        }
    }

    /** The kept interface redeclares the default as abstract. */
    public interface IterAbs extends Iterator<String> {
        @Override
        void forEachRemaining(java.util.function.Consumer<? super String> action);
    }

    public void jdkDefaultAbs(IterAbs it) {
        it.forEachRemaining(null);
    }

    /**
     * The class extends Thread and implements Iterator. forEachRemaining
     * is Iterator's; getContextClassLoader is not involved.
     */
    public abstract static class ThreadIter extends Thread implements Iterator<String> {
        public void onUnrelatedSuper() {
            forEachRemaining(null);
        }
    }

    /** Framework interface method, owner is the framework type. */
    public boolean fwDirect(Validator v) {
        return v.supports(String.class);
    }

    /** Framework interface default, owner is the framework type. */
    public boolean fwDefaultDirect(Resource r) {
        return r.isReadable();
    }

    /** Framework method inherited through a kept interface. */
    public interface ValIface extends Validator {}

    public boolean fwThroughIface(ValIface v) {
        return v.supports(String.class);
    }

    /** Framework default inherited through a kept interface. */
    public interface ResIface extends Resource {}

    public boolean fwDefaultIface(ResIface r) {
        return r.isReadable();
    }

    /** Kept app interface, kept library interface, framework interface. */
    public interface OnLibVal extends LibVal {}

    public boolean fwThroughLib(OnLibVal v) {
        return v.supports(String.class);
    }

    /** The library interface redeclares the framework method as abstract. */
    public boolean fwAbsLib(LibValAbs v) {
        return v.supports(String.class);
    }

    /** The kept interface redeclares the framework default as abstract. */
    public interface ResAbs extends Resource {
        @Override
        boolean isReadable();
    }

    public boolean fwDefaultAbs(ResAbs r) {
        return r.isReadable();
    }

    /** Framework method inherited through a kept subclass. */
    public static class OnFw extends R6Fw {
        public void inherited() {
            ping();
        }

        public int inheritedField() {
            return count;
        }
    }

    /** Kept app, kept library, framework class. */
    public static class OnLibFw extends LibFw {
        public void inherited() {
            ping();
        }

        public int inheritedField() {
            return count;
        }
    }

    /** The kept class declares ping. super must still name R6Fw. */
    public static class BothFw extends R6Fw {
        @Override
        public void ping() {
            super.ping();
        }

        public void virt() {
            ping();
        }
    }

    /** Instance field inherited from a JDK class. */
    public static class InStream extends FilterInputStream {
        public InStream(InputStream in) {
            super(in);
        }

        public boolean readIn() {
            return in != null;
        }

        public boolean readSuper() {
            return super.in != null;
        }
    }

    /** The kept class declares a field of the same name. super.in is the JDK field. */
    public static class HideIn extends FilterInputStream {
        protected InputStream in;

        public HideIn(InputStream in) {
            super(in);
        }

        public boolean own() {
            return this.in != null;
        }

        public boolean sup() {
            return super.in != null;
        }
    }

    /** Static method inherited from Thread. MIN_PRIORITY is a constant, so javac folds it. */
    public static class StatThread extends Thread {
        public Thread cur() {
            return currentThread();
        }

        public int pri() {
            return MIN_PRIORITY;
        }
    }

}
