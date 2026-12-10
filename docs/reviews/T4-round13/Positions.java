package positions;

import java.lang.annotation.*;
import java.util.*;
import java.util.function.Function;
import org.jspecify.annotations.Nullable;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.context.annotation.*;

public class Positions {
    static class Local {
        static int run() { @Nullable String label="pear"; return label.length(); }
    }
    static class Param<@Nullable T> {}
    static class Bound<T extends @Nullable Object> {}
    static class Throws { void run() throws @Nullable Exception {} }
    static class Receiver { void run(@Nullable Receiver this) {} }
    static class Array { String @Nullable [] items; }
    static class Component { @Nullable String[] items; }
    static class Wild { List<? extends @Nullable String> items; }
    static class Lambda {
        static int run() { Function<String,Integer> f=(@Nullable String s)->s.length(); return f.apply("fig"); }
    }
    record Fruit(int n) { @Autowired(required=false) Fruit {} }
    @Retention(RetentionPolicy.RUNTIME) @interface Spices {
        Scope[] value() default {@Scope(proxyMode=ScopedProxyMode.INTERFACES)};
    }
    @Spices({@Scope(proxyMode=ScopedProxyMode.TARGET_CLASS),@Scope(proxyMode=ScopedProxyMode.NO)})
    static class Dish {}
    @PropertySource("first") @PropertySource("second") static class Repeat {}
    public static void main(String[] args) throws Exception {
        System.out.println("LOCAL/LAMBDA "+Local.run()+" "+Lambda.run());
        System.out.println("PARAM "+Arrays.toString(Param.class.getTypeParameters()[0].getAnnotations()));
        System.out.println("BOUND "+Arrays.toString(Bound.class.getTypeParameters()[0].getAnnotatedBounds()[0].getAnnotations()));
        System.out.println("THROWS "+Arrays.toString(Throws.class.getDeclaredMethod("run").getAnnotatedExceptionTypes()[0].getAnnotations()));
        System.out.println("RECEIVER "+Arrays.toString(Receiver.class.getDeclaredMethod("run").getAnnotatedReceiverType().getAnnotations()));
        for(Class<?> c:List.of(Array.class,Component.class,Wild.class))
            System.out.println(c.getSimpleName()+" "+c.getDeclaredField("items").getAnnotatedType());
        System.out.println("COMPACT "+Fruit.class.getDeclaredConstructors()[0].getAnnotation(Autowired.class).required());
        System.out.println("DEFAULT "+((Scope[])Spices.class.getMethod("value").getDefaultValue())[0].proxyMode());
        for(Scope s:Dish.class.getAnnotation(Spices.class).value()) System.out.println("NESTED "+s.proxyMode());
        for(PropertySource p:Repeat.class.getAnnotationsByType(PropertySource.class)) System.out.println("REPEAT "+p.value()[0]);
        System.out.println("PACKAGE "+Arrays.toString(Positions.class.getPackage().getAnnotations()));
    }
}
