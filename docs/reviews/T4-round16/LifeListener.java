package review;

import java.lang.reflect.*;
import java.util.*;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationListener;
import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.beans.factory.support.RootBeanDefinition;
import org.springframework.util.ClassUtils;

public class LifeListener implements ApplicationListener<ApplicationReadyEvent> {
    static Object field(Object obj,String key) throws ReflectiveOperationException {
        for(Class<?> c=obj.getClass();c!=null;c=c.getSuperclass()) {
            try {Field f=c.getDeclaredField(key);f.setAccessible(true);return f.get(obj);}
            catch(NoSuchFieldException e) {continue;}
        }
        throw new NoSuchFieldException(key);
    }
    public void onApplicationEvent(ApplicationReadyEvent event) {
        var ctx=event.getApplicationContext();
        var factory=(DefaultListableBeanFactory)ctx.getBeanFactory();
        try {
            for(var n:factory.getBeanDefinitionNames()) {
                var bean=factory.getSingleton(n);
                if(bean==null) continue;
                if(bean.getClass().getName().endsWith(".MapperScannerConfigurer")) {
                    var props=factory.getBeanDefinition(n).getPropertyValues();
                    System.out.println("MAPPER_SCAN\t"+n+"\t"+props.get("annotationClass")+"\t"+props.get("basePackage"));
                }
                if (bean instanceof org.springframework.beans.factory.FactoryBean<?> fb && bean.getClass().getName().contains("MapperFactoryBean"))
                    System.out.println("MAPPER_PRODUCT\t"+n+"\t"+fb.getObjectType().getName());
                if (bean instanceof org.springframework.aop.framework.Advised advised) {
                    var target=advised.getTargetSource().getTargetClass();
                    for(var advisor:advised.getAdvisors())
                        System.out.println("ADVISOR\t"+n+"\t"+(target==null?"":target.getName())+"\t"+advisor.getAdvice().getClass().getName());
                }
                String host=ClassUtils.getUserClass(bean).getName();
                var d=(RootBeanDefinition)factory.getMergedBeanDefinition(n);
                System.out.println("DEFINITION\t"+n+"\t"+host+"\t"+Arrays.toString(d.getInitMethodNames())+"\t"+Arrays.toString(d.getDestroyMethodNames()));
            }
            for(var pp:factory.getBeanPostProcessors()) {
                if(!(pp instanceof org.springframework.beans.factory.annotation.InitDestroyAnnotationBeanPostProcessor)) continue;
                var cache=(Map<?,?>)field(pp,"lifecycleMetadataCache");
                for(var e:cache.entrySet()) for(String key:List.of("checkedInitMethods","checkedDestroyMethods")) {
                    var methods=(Collection<?>)field(e.getValue(),key);
                    if(methods!=null) for(Object m:methods) System.out.println("INSTALLED\t"+((Class<?>)e.getKey()).getName()+"\t"+key+"\t"+field(m,"method"));
                }
            }
            var adapters=(Map<?,?>)field(factory,"disposableBeans");
            for(var e:adapters.entrySet()) {
                Object a=e.getValue();
                if(!a.getClass().getName().endsWith(".DisposableBeanAdapter")) continue;
                System.out.println("ADAPTER\t"+e.getKey()+"\t"+ClassUtils.getUserClass(field(a,"bean")).getName()+"\t"+
                field(a,"invokeDisposableBean")+"\t"+field(a,"invokeAutoCloseable")+"\t"+Arrays.toString((String[])field(a,"destroyMethodNames")));
            }
        } catch(ReflectiveOperationException ex) {throw new IllegalStateException(ex);}
        System.out.println("LIFE_READY");ctx.close();System.out.println("LIFE_CLOSED");System.exit(0);
    }
}
