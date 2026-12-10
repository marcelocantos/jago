package hierarchy;

import java.lang.annotation.*;
import org.springframework.context.annotation.*;
import org.springframework.stereotype.Component;

public class TypeHierarchy {
    @Retention(RetentionPolicy.RUNTIME) @Target(ElementType.TYPE) @Inherited
    @Import(Imported.class) @interface Enables {}
    static class Imported {
        @Bean String registered() { return "from import"; }
    }
    @Enables static class Parent {}
    @Component static class Child extends Parent {}
    @Enables interface Contract {}
    @Component static class Impl implements Contract {}
    @Enables static class Outer { @Component static class Inner {} }
    public static void main(String[] args) {
        for (Class<?> entry : new Class<?>[]{Child.class,Impl.class,Outer.Inner.class}) {
            try (var c=new AnnotationConfigApplicationContext(entry)) {
                System.out.println("HIERARCHY "+entry.getName()+" declared="+(entry.getDeclaredAnnotation(Enables.class)!=null)
                    +" inherited="+(entry.getAnnotation(Enables.class)!=null)+" imported="+c.containsBean("registered"));
            }
        }
    }
}
