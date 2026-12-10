package role;

import java.lang.annotation.*;
import org.springframework.context.annotation.*;
import org.springframework.stereotype.Component;

public class Roles {
    @Target(ElementType.TYPE) @Retention(RetentionPolicy.RUNTIME)
    @Configuration(proxyBeanMethods=false) @interface First {}
    @Target(ElementType.TYPE) @Retention(RetentionPolicy.RUNTIME)
    @First @interface Second {}
    @Target(ElementType.TYPE) @Retention(RetentionPolicy.RUNTIME)
    @Second @interface Third {}
    @Third static class Deep {
        @Override public String toString() { return "deep"; }
    }
    @Configuration(proxyBeanMethods=false) static class Parent {
        @Bean String inheritedDish() { return "parent"; }
    }
    @Component static class Child extends Parent {}
    interface Factories {
        @Bean default String interfaceDish() { return "interface"; }
    }
    @Component static class Implementor implements Factories {}
    @Configuration(proxyBeanMethods=false) static class Outer {
        static class Nested {}
    }
    public static void main(String[] args) {
        try (var c=new AnnotationConfigApplicationContext(Deep.class,Child.class,Implementor.class,Outer.class)) {
            var f=c.getBeanFactory();
            for(var n:f.getBeanDefinitionNames()) {
                var d=f.getBeanDefinition(n);
                if(n.startsWith("org.springframework.")) continue;
                System.out.printf("ROLE %s %s %s %s %s%n",n,d.getBeanClassName(),
                    d.getAttribute("org.springframework.context.annotation.ConfigurationClassPostProcessor.configurationClass"),
                    d.getFactoryBeanName(),d.getFactoryMethodName());
            }
            System.out.println("DISH "+c.getBean("inheritedDish")+" "+c.getBean("interfaceDish"));
            System.out.println("ENCLOSING "+c.getBeansOfType(Outer.Nested.class).size());
        }
    }
}
