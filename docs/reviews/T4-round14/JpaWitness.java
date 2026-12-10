package review;

import java.io.PrintWriter;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Map;
import javax.persistence.EntityManagerFactory;
import org.hibernate.internal.SessionFactoryImpl;
import org.hibernate.jpa.event.spi.Callback;
import org.springframework.context.ApplicationContext;

/** Inspect already registered callbacks without writing entities or invoking callbacks. */
public class JpaWitness {
    public static void read(ApplicationContext ctx, PrintWriter out) {
        SessionFactoryImpl sf = ctx.getBean(EntityManagerFactory.class).unwrap(SessionFactoryImpl.class);
        Object registry = sf.getEventEngine().getCallbackRegistry();
        try {
            for (String family : new String[]{"preCreates","preUpdates"}) {
                Field f = registry.getClass().getDeclaredField(family);
                f.setAccessible(true);
                Map<?,?> installed = (Map<?,?>) f.get(registry);
                for (Map.Entry<?,?> e : installed.entrySet()) {
                    Class<?> entity = (Class<?>)e.getKey();
                    if (!entity.getName().startsWith("vip.eladmin.")) continue;
                    for (Callback cb : (Callback[])e.getValue()) {
                        Field mf = cb.getClass().getDeclaredField("callbackMethod");
                        mf.setAccessible(true);
                        Method m = (Method)mf.get(cb);
                        for (Class<?> c=entity; c!=null; c=c.getSuperclass()) {
                            javax.persistence.EntityListeners declared = c.getDeclaredAnnotation(javax.persistence.EntityListeners.class);
                            if (declared!=null && java.util.Arrays.asList(declared.value()).contains(m.getDeclaringClass()))
                                out.println("OBS\tjpa-callback\t"+c.getName()+"\t"+family+"\t"+entity.getName()+"\t"+m.getDeclaringClass().getName()+"."+m.getName());
                        }
                    }
                }
            }
        } catch (ReflectiveOperationException e) { throw new IllegalStateException(e); }
    }
}
