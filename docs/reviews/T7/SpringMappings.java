// Resolve declarations using the Spring MVC binary shipped in each selected jar.
import java.util.Collection;

import org.springframework.core.MethodIntrospector;
import org.springframework.web.servlet.mvc.method.RequestMappingInfo;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;

public class SpringMappings extends RequestMappingHandlerMapping {
    public static void main(String[] args) throws Exception {
        SpringMappings spring = new SpringMappings();
        for (String name : args) {
            Class<?> type = Class.forName(name, false, SpringMappings.class.getClassLoader());
            var info = MethodIntrospector.selectMethods(type,
                (MethodIntrospector.MetadataLookup<RequestMappingInfo>) method ->
                    spring.getMappingForMethod(method, type));
            for (var entry : info.entrySet()) {
                var verbs = entry.getValue().getMethodsCondition().getMethods();
                Collection<?> paths;
                try {
                    paths = (Collection<?>) RequestMappingInfo.class.getMethod("getPatternValues").invoke(entry.getValue());
                } catch (NoSuchMethodException olderSpring) {
                    Object condition = RequestMappingInfo.class.getMethod("getPatternsCondition").invoke(entry.getValue());
                    paths = (Collection<?>) condition.getClass().getMethod("getPatterns").invoke(condition);
                }
                for (Object path : paths) {
                    System.out.println(name + "\t" + entry.getKey().getName() + java.lang.invoke.MethodType.methodType(entry.getKey().getReturnType(), entry.getKey().getParameterTypes()).descriptorString() + "\t" + verbs + "\t" + path);
                }
            }
        }
    }
}
