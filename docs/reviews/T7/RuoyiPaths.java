import cn.iocoder.yudao.framework.web.config.WebProperties;
import cn.iocoder.yudao.framework.web.config.YudaoWebAutoConfiguration;
import java.lang.invoke.MethodType;
import org.springframework.core.MethodIntrospector;
import org.springframework.web.servlet.mvc.method.RequestMappingInfo;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;

public class RuoyiPaths extends RequestMappingHandlerMapping {
    public static void main(String[] args) throws Exception {
        var product = new YudaoWebAutoConfiguration().webMvcRegistrations(new WebProperties())
                .getRequestMappingHandlerMapping();
        var configured = new RuoyiPaths();
        configured.setPathPrefixes(product.getPathPrefixes());
        var plain = new RuoyiPaths();
        for (String name : args) {
            Class<?> type = Class.forName(name, false, RuoyiPaths.class.getClassLoader());
            var routes = MethodIntrospector.selectMethods(type,
                    (MethodIntrospector.MetadataLookup<RequestMappingInfo>) m -> plain.getMappingForMethod(m, type));
            for (var entry : routes.entrySet()) {
                var m = entry.getKey();
                var actual = configured.getMappingForMethod(m, type);
                String id = m.getName() + MethodType.methodType(m.getReturnType(), m.getParameterTypes()).descriptorString();
                for (String path : entry.getValue().getPatternValues()) {
                    String served = actual.getPatternValues().stream()
                            .filter(p -> p.equals(path) || p.equals("/admin-api" + path) || p.equals("/app-api" + path))
                            .findFirst().orElseThrow();
                    System.out.println(name + "\t" + id + "\t" + path + "\t" + served + "\t" + entry.getValue().getMethodsCondition().getMethods());
                }
            }
        }
    }
}
