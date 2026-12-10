package review;

import java.util.Arrays;
import org.aspectj.lang.annotation.Aspect;
import org.springframework.aop.framework.Advised;
import org.springframework.aop.aspectj.AbstractAspectJAdvice;
import org.springframework.aop.support.AopUtils;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationListener;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.util.ClassUtils;
import org.springframework.web.method.ControllerAdviceBean;

public final class StartupWitness implements ApplicationListener<ApplicationReadyEvent> {
    private static boolean app(Class<?> type) {
        return type != null && type.getName().startsWith("org.springframework.samples.petclinic.");
    }

    @Override
    public void onApplicationEvent(ApplicationReadyEvent event) {
        var context = event.getApplicationContext();
        var factory = context.getBeanFactory();
        for (String name : factory.getBeanDefinitionNames()) {
            var definition = factory.getBeanDefinition(name);
            Object bean = factory.getSingleton(name);
            if (bean == null) continue;
            Class<?> type = ClassUtils.getUserClass(AopUtils.getTargetClass(bean));
            if (app(type)) {
                System.out.printf("BEAN %s %s configuration=%s aspect=%s candidate=%s%n",
                    name, type.getName(), AnnotatedElementUtils.hasAnnotation(type, Configuration.class),
                    AnnotatedElementUtils.hasAnnotation(type, Aspect.class),
                    definition.getAttribute("org.springframework.context.annotation.ConfigurationClassPostProcessor.configurationClass"));
            }
            if (bean instanceof org.springframework.data.repository.core.support.RepositoryFactoryBeanSupport
                    && context.getBean(name) instanceof Advised repository) {
                for (var iface : repository.getProxiedInterfaces()) {
                    if (app(iface)) System.out.println("REPOSITORY " + name + " " + iface.getName());
                }
            }
            for (Class<?> role : new Class<?>[] {
                    org.springframework.beans.factory.config.BeanPostProcessor.class,
                    org.springframework.beans.factory.config.BeanFactoryPostProcessor.class,
                    org.springframework.context.annotation.ImportSelector.class,
                    org.springframework.context.annotation.ImportBeanDefinitionRegistrar.class,
                    org.springframework.context.annotation.Condition.class,
                    org.springframework.context.ApplicationContextInitializer.class, ApplicationListener.class,
                    org.springframework.core.convert.converter.Converter.class,
                    org.springframework.core.convert.converter.ConverterFactory.class,
                    org.springframework.core.convert.converter.GenericConverter.class,
                    org.springframework.web.servlet.HandlerInterceptor.class, jakarta.servlet.Filter.class }) {
                if (app(type) && role.isInstance(bean))
                    System.out.println("ROLE " + type.getName() + " " + role.getName());
            }
            if (bean instanceof Advised proxy) {
                for (var iface : proxy.getProxiedInterfaces()) {
                    if (app(iface)) System.out.println("PROXY " + name + " " + iface.getName());
                }
                for (var advisor : proxy.getAdvisors()) {
                    if (advisor.getAdvice() instanceof AbstractAspectJAdvice advice
                            && app(advice.getAspectJAdviceMethod().getDeclaringClass())) {
                        System.out.println("ADVISOR " + name + " " + advice.getAspectJAdviceMethod());
                    }
                }
            }
            if (definition.getFactoryBeanName() != null && definition.getFactoryMethodName() != null) {
                System.out.println("FACTORY " + definition.getFactoryBeanName() + " " + definition.getFactoryMethodName() + " " + name);
            }
        }
        for (var advice : ControllerAdviceBean.findAnnotatedBeans(context)) {
            if (app(advice.getBeanType())) System.out.println("ADVICE " + advice.getBeanType().getName());
        }
        try {
            var repository = context.getBean("springDataOwnerRepository");
            var method = repository.getClass().getMethod("findByLastName", String.class);
            var owners = (java.util.Collection<?>) method.invoke(repository, "Franklin");
            System.out.println("QUERY Franklin " + owners.size());
        } catch (ReflectiveOperationException ex) { throw new IllegalStateException(ex); }
        for (var mapping : context.getBeansOfType(org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping.class).values()) {
            mapping.getHandlerMethods().forEach((route, handler) -> {
                if (app(handler.getBeanType())) System.out.println("ROUTE " + handler.getBeanType().getName() + " "
                        + handler.getMethod().getName() + " " + route.getMethodsCondition().getMethods());
            });
        }
        System.out.println("WITNESS_READY " + Arrays.toString(context.getEnvironment().getActiveProfiles()));
        context.close();
    }
}
