package review;

import java.lang.annotation.Annotation;
import java.lang.reflect.Method;
import java.util.*;
import org.springframework.aop.framework.Advised;
import org.springframework.aop.aspectj.AbstractAspectJAdvice;
import org.springframework.aop.support.AopUtils;
import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;
import org.springframework.boot.autoconfigure.AutoConfigurationPackages;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationListener;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.boot.autoconfigure.condition.ConditionEvaluationReport;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.scheduling.annotation.ScheduledAnnotationBeanPostProcessor;
import org.springframework.scheduling.support.ScheduledMethodRunnable;
import org.springframework.util.ClassUtils;
import org.springframework.web.method.ControllerAdviceBean;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter;

/** Reads the running container after refresh. Compiles against each service's own Spring. */
public class BootWitness implements ApplicationListener<ApplicationReadyEvent> {
    private java.io.PrintWriter evidence;
    private boolean app(String name) {
        return name != null && (name.startsWith("org.linlinjava.") || name.startsWith("com.macro.mall."));
    }
    private void row(String kind, String name, Object... details) {
        if (app(name)) {
            evidence.print("OBS\t" + kind + "\t" + name);
            for (Object detail : details) evidence.print("\t" + detail);
            evidence.println();
        }
    }
    private static String name(Object bean) {
        return ClassUtils.getUserClass(AopUtils.getTargetClass(bean)).getName();
    }
    @Override public void onApplicationEvent(ApplicationReadyEvent event) {
        try { evidence=new java.io.PrintWriter("observations.tsv","UTF-8"); }
        catch (java.io.IOException e) { throw new IllegalStateException(e); }
        ConfigurableApplicationContext ctx = event.getApplicationContext();
        ConfigurableListableBeanFactory f = ctx.getBeanFactory();
        System.out.println("SCANROOT " + AutoConfigurationPackages.get(f));
        java.io.PrintWriter registry;
        try { registry=new java.io.PrintWriter("all-definitions.tsv","UTF-8"); }
        catch (java.io.IOException e) { throw new IllegalStateException(e); }
        for (String key : f.getBeanDefinitionNames()) {
            BeanDefinition def = f.getBeanDefinition(key);
            Object candidate = def.getAttribute("org.springframework.context.annotation.ConfigurationClassPostProcessor.configurationClass");
            row("definition", def.getBeanClassName(), key, candidate);
            Object bean = f.getSingleton(key);
            registry.println(key+"\t"+def.getBeanClassName()+"\t"+(bean==null?"":name(bean))+"\t"+candidate);
            if (bean == null) continue;
            Class<?> type = ClassUtils.getUserClass(AopUtils.getTargetClass(bean));
            String n = type.getName();
            row("singleton", n, key, candidate);
            String creator = def.getFactoryBeanName();
            if (creator != null && f.containsSingleton(creator))
                row("factory", name(f.getSingleton(creator)), def.getFactoryMethodName(),key);
            if (app(n)) {
                // These two callbacks set a private field to this. Read that field only.
                if (n.equals("org.linlinjava.litemall.core.system.SystemInistService") ||
                    n.equals("org.linlinjava.litemall.core.task.TaskService")) {
                    try {
                        String field = java.beans.Introspector.decapitalize(type.getSimpleName());
                        java.lang.reflect.Field self=type.getDeclaredField(field);
                        self.setAccessible(true);
                        row("initialized-self",n,field,self.get(bean)==bean);
                    } catch (ReflectiveOperationException e) { throw new IllegalStateException(e); }
                }
                ConfigurationProperties binding=AnnotatedElementUtils.findMergedAnnotation(type,ConfigurationProperties.class);
                if (binding!=null) row("configuration-properties",n,key,binding.prefix());
                for (Class<?> iface : ClassUtils.getAllInterfacesForClass(type))
                    row("interface", n, iface.getName());
                for (Method m : type.getMethods())
                    for (Annotation a : m.getAnnotations())
                        row("method-annotation",n,m.getName(),a.annotationType().getName());
                for (Annotation a : type.getAnnotations()) row("class-annotation",n,a.annotationType().getName());
            }
            if (bean instanceof Advised) {
                for (org.springframework.aop.Advisor advisor : ((Advised)bean).getAdvisors())
                    row("advised-by",n,advisor.getClass().getName(),advisor.getAdvice().getClass().getName());
                for (org.springframework.aop.Advisor a : ((Advised)bean).getAdvisors())
                    if (a.getAdvice() instanceof AbstractAspectJAdvice) {
                        Method m = ((AbstractAspectJAdvice)a.getAdvice()).getAspectJAdviceMethod();
                        row("aspect",m.getDeclaringClass().getName(),m.getName());
                    }
            }
            if (bean instanceof org.mybatis.spring.mapper.MapperFactoryBean)
                row("mapper", ((org.mybatis.spring.mapper.MapperFactoryBean<?>)bean).getMapperInterface().getName(),key);
            if (bean instanceof ScheduledAnnotationBeanPostProcessor) {
                for (org.springframework.scheduling.config.ScheduledTask t : ((ScheduledAnnotationBeanPostProcessor)bean).getScheduledTasks()) {
                    Runnable r=t.getTask().getRunnable();
                    if (r instanceof ScheduledMethodRunnable) {
                        ScheduledMethodRunnable task=(ScheduledMethodRunnable)r;
                        row("scheduled",name(task.getTarget()),task.getMethod().getName());
                    }
                }
            }
            if (bean instanceof RequestMappingHandlerAdapter) {
                RequestMappingHandlerAdapter a = (RequestMappingHandlerAdapter)bean;
                for (Object x : a.getMessageConverters()) row("message-converter",name(x));
                for (Object x : a.getArgumentResolvers()) row("argument-resolver",name(x));
            }
        }
        for (ControllerAdviceBean a : ControllerAdviceBean.findAnnotatedBeans(ctx))
            if(a.getBeanType()!=null) row("advice",a.getBeanType().getName());
        ConditionEvaluationReport.get(f).getConditionAndOutcomesBySource().forEach((source,outcomes)->{
            for (ConditionEvaluationReport.ConditionAndOutcome outcome : outcomes)
                row("condition",outcome.getCondition().getClass().getName(),source,outcome.getOutcome().isMatch());
        });
        registry.close();
        evidence.close();
        System.out.println("WITNESS_READY");
        ctx.close();
        System.exit(0);
    }
}
