package review;

import java.io.*;
import java.nio.file.*;
import java.util.*;
import org.objectweb.asm.ClassReader;

/** Follow all archived supertypes, including non-bean registration callbacks. */
public class Extensions {
    static final Set<String> roles=new TreeSet<>(List.of(
        "org.springframework.beans.factory.config.BeanPostProcessor",
        "org.springframework.beans.factory.config.BeanFactoryPostProcessor",
        "org.springframework.beans.factory.support.BeanDefinitionRegistryPostProcessor",
        "org.springframework.context.annotation.ImportSelector","org.springframework.context.annotation.ImportBeanDefinitionRegistrar",
        "org.springframework.context.annotation.Condition","org.springframework.context.ApplicationContextInitializer",
        "org.springframework.context.ApplicationListener","org.springframework.boot.ApplicationRunner","org.springframework.boot.CommandLineRunner",
        "org.springframework.format.Formatter","org.springframework.format.FormatterRegistrar","org.springframework.format.AnnotationFormatterFactory",
        "org.springframework.core.convert.converter.Converter","org.springframework.core.convert.converter.GenericConverter","org.springframework.core.convert.converter.ConverterFactory",
        "javax.servlet.Filter","jakarta.servlet.Filter","org.springframework.web.servlet.HandlerInterceptor",
        "org.springframework.web.method.support.HandlerMethodArgumentResolver","org.springframework.http.converter.HttpMessageConverter",
        "org.springframework.web.servlet.mvc.method.annotation.RequestBodyAdvice","org.springframework.web.servlet.mvc.method.annotation.ResponseBodyAdvice",
        "org.springframework.web.servlet.config.annotation.WebMvcConfigurer"));
    static final Map<String,List<String>> parents=new HashMap<>();
    static void walk(String name, Set<String> seen) throws IOException {
        if(!seen.add(name)) return;
        if(!parents.containsKey(name)) {
            List<String> list=new ArrayList<>();
            try(var in=Extensions.class.getClassLoader().getResourceAsStream(name+".class")) {
                if(in!=null) {
                    ClassReader r=new ClassReader(in);
                    if(r.getSuperName()!=null) list.add(r.getSuperName());
                    list.addAll(List.of(r.getInterfaces()));
                } else System.err.println("unavailable parent "+name);
            }
            parents.put(name,list);
        }
        for(String p:parents.get(name)) walk(p,seen);
    }
    public static void main(String[] args) throws IOException {
        for(String line:Files.readAllLines(Path.of(args[0]))) {
            String c=line.split("\t")[0];
            var closure=new TreeSet<String>();
            walk(c,closure);
            for(String sup:closure) if(roles.contains(sup.replace('/','.'))) System.out.println(c+"\t"+sup);
        }
    }
}
