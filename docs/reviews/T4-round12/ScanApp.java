package recipe;

import org.springframework.context.annotation.AnnotationConfigApplicationContext;
import org.springframework.context.annotation.ComponentScan;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Scope;
import org.springframework.context.annotation.ScopedProxyMode;

@Configuration(proxyBeanMethods = false)
@ComponentScan("cookbook")
@Scope(proxyMode = ScopedProxyMode.NO)
public class ScanApp {
    public static void main(String[] args) {
        try (var context = new AnnotationConfigApplicationContext(ScanApp.class)) {
            System.out.println("RECIPE " + context.getBean("recipeTitle"));
            System.out.println("SCOPE " + ScanApp.class.getAnnotation(Scope.class).proxyMode().name());
        }
    }
}
