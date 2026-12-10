package review;

import java.nio.file.*;
import java.util.*;

public class RoleInventory {
    public static void main(String[] args) throws Exception {
        var roots = List.of(
            "org.springframework.context.annotation.Configuration",
            "org.springframework.boot.autoconfigure.SpringBootApplication",
            "org.springframework.web.bind.annotation.ControllerAdvice",
            "org.aspectj.lang.annotation.Aspect",
            "org.springframework.beans.factory.config.BeanPostProcessor",
            "org.springframework.beans.factory.config.BeanFactoryPostProcessor",
            "org.springframework.context.annotation.ImportSelector",
            "org.springframework.context.annotation.ImportBeanDefinitionRegistrar",
            "org.springframework.context.annotation.Condition",
            "org.springframework.context.ApplicationContextInitializer",
            "org.springframework.context.ApplicationListener",
            "org.springframework.web.WebApplicationInitializer",
            "org.springframework.core.convert.converter.Converter",
            "org.springframework.core.convert.converter.GenericConverter",
            "org.springframework.core.convert.converter.ConverterFactory",
            "org.springframework.format.Formatter",
            "org.springframework.web.servlet.HandlerInterceptor",
            "org.springframework.web.servlet.mvc.method.annotation.RequestBodyAdvice",
            "org.springframework.web.servlet.mvc.method.annotation.ResponseBodyAdvice",
            "jakarta.servlet.Filter");
        Path classDir = Path.of(args[0]);
        try (var files = Files.walk(classDir)) {
            for (var path : files.filter(p -> p.toString().endsWith(".class")).sorted().toList()) {
                String name = classDir.relativize(path).toString().replace('/', '.');
                Class<?> cls = Class.forName(name.substring(0, name.length()-6), false, RoleInventory.class.getClassLoader());
                for (var root : roots) {
                    Class<?> role = Class.forName(root);
                    if (role.isAssignableFrom(cls) || (role.isAnnotation() &&
                            org.springframework.core.annotation.AnnotatedElementUtils.hasAnnotation(
                                    cls, role.asSubclass(java.lang.annotation.Annotation.class)))) {
                        System.out.println(root + " " + cls.getName());
                    }
                }
            }
        }
    }
}
