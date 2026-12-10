package entry;

import org.springframework.beans.factory.support.*;
import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;
import org.springframework.boot.*;
import org.springframework.context.annotation.*;
import org.springframework.core.type.AnnotationMetadata;

@Configuration(proxyBeanMethods=false)
@Import({Routes.Registrar.class, Routes.Selector.class, Routes.Post.class})
@ComponentScan("${outside.scan}")
public class Routes {
    static String name(String suffix) { return String.join(".", "hidden", suffix); }
    public static void main(String[] args) {
        var app = new SpringApplication(Routes.class);
        app.setWebApplicationType(WebApplicationType.NONE);
        app.run(args);
    }
    @Bean DefaultListableBeanFactory frameworkMaker() { return new DefaultListableBeanFactory(); }
    @Bean ApplicationRunner check(org.springframework.context.ApplicationContext c) {
        return args -> {
            for(String n : new String[]{"scanHit","registered",name("Selected"),"posted","product","made"}) {
                System.out.println("ROUTE\t"+n+"\t"+c.getBean(n).getClass().getName());
            }
        };
    }
    public static class Registrar implements ImportBeanDefinitionRegistrar {
        public void registerBeanDefinitions(AnnotationMetadata m, BeanDefinitionRegistry r) {
            r.registerBeanDefinition("registered",BeanDefinitionBuilder.genericBeanDefinition(name("Registered")).getBeanDefinition());
            r.registerBeanDefinition("product",BeanDefinitionBuilder.genericBeanDefinition(name("Maker")).getBeanDefinition());
            var bd=new RootBeanDefinition();
            bd.setFactoryBeanName("frameworkMaker");
            bd.setFactoryMethodName("createBean");
            bd.getConstructorArgumentValues().addIndexedArgumentValue(0,name("Made"),"java.lang.Class");
            r.registerBeanDefinition("made",bd);
        }
    }
    public static class Selector implements ImportSelector {
        public String[] selectImports(AnnotationMetadata m) {return new String[]{name("Selected")};}
    }
    public static class Post implements BeanDefinitionRegistryPostProcessor {
        public void postProcessBeanDefinitionRegistry(BeanDefinitionRegistry r) {
            r.registerBeanDefinition("posted",BeanDefinitionBuilder.genericBeanDefinition(name("Posted")).getBeanDefinition());
        }
        public void postProcessBeanFactory(ConfigurableListableBeanFactory f) {}
    }
}
