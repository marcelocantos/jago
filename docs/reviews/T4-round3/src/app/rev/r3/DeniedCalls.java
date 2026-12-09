package rev.r3;

import java.lang.instrument.ClassDefinition;
import java.lang.instrument.Instrumentation;
import java.lang.invoke.MethodHandles;
import java.lang.reflect.AnnotatedElement;
import java.lang.reflect.Field;
import java.lang.reflect.Proxy;
import javax.script.ScriptEngine;
import javax.script.ScriptEngineManager;

/** Calls whose owner is in a denied package, and the Class case that is not. */
public class DeniedCalls {
    public interface Mine extends ScriptEngine {}

    public Object onEngine(ScriptEngine engine) throws Exception {
        return engine.eval("1");
    }

    public Object onMine(Mine engine) throws Exception {
        return engine.eval("1");
    }

    public Object engineByName() throws Exception {
        return new ScriptEngineManager().getEngineByName("js");
    }

    public Object proxy(ClassLoader loader) {
        return Proxy.newProxyInstance(loader, new Class<?>[] {Runnable.class}, (p, m, a) -> null);
    }

    public Object handler(Object proxy) {
        return Proxy.getInvocationHandler(proxy);
    }

    public void redefine(Instrumentation inst) throws Exception {
        inst.redefineClasses(new ClassDefinition[0]);
    }

    public Object annotationOnInterface(AnnotatedElement element) {
        return element.getAnnotation(Override.class);
    }

    public Object annotationOnClass(Class<?> type) {
        return type.getAnnotation(Override.class);
    }

    public java.lang.invoke.VarHandle varHandle(Field field) throws Exception {
        return MethodHandles.lookup().unreflectVarHandle(field);
    }

    public void rmi() throws Exception {
        java.rmi.Naming.lookup("rmi://localhost/x");
    }

    public Object jndi() throws Exception {
        return new javax.naming.InitialContext().lookup("x");
    }
}
