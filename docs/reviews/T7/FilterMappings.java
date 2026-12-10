import cn.keking.config.WebConfig;
import java.util.TreeSet;
import org.springframework.boot.web.servlet.FilterRegistrationBean;

public class FilterMappings {
    public static void main(String[] args) throws Exception {
        var config = new WebConfig();
        for (var method : WebConfig.class.getDeclaredMethods()) {
            if (method.getReturnType() != FilterRegistrationBean.class) continue;
            var registration = (FilterRegistrationBean<?>) method.invoke(config);
            var paths = new TreeSet<>(registration.getUrlPatterns());
            if (paths.isEmpty()) paths.add("/*");
            System.out.println(registration.getFilter().getClass().getName() + "\t" + String.join(" ", paths));
        }
    }
}
