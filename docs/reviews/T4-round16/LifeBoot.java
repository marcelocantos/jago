package audit.life;

import org.springframework.context.annotation.*;

@Configuration(proxyBeanMethods=false)
public class LifeBoot {
    interface Valve {}
    static class Actual implements Valve {
        public void warm() { System.out.println("CALL warm"); }
        public void cool() { System.out.println("CALL cool"); }
    }
    static class Spare {
        public void cool() { System.out.println("CALL spare"); }
    }
    static Valve make() { return new Actual(); }
    @Bean(initMethod="warm",destroyMethod="cool") Valve valve() {
        new Spare();
        return make();
    }
    public static void main(String[] args) {
        try(var ctx=new AnnotationConfigApplicationContext(LifeBoot.class)) {
            System.out.println("PRODUCT "+ctx.getBean("valve").getClass().getName());
        }
    }
}
