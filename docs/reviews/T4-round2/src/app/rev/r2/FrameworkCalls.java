package rev.r2;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.List;
import java.util.function.BiFunction;
import org.springframework.util.ClassUtils;
import org.springframework.util.ReflectionUtils;
import org.springframework.util.StringUtils;

// Modelled members whose dynamic argument is not argument 0.
// See modelcheck.go. Each member is used only in the shape named here,
// because one non-constant site opens the member.
public class FrameworkCalls {
    public static String id(String s) {
        return s;
    }

    public Method nameConstant(Class<?> type) {
        return ReflectionUtils.findMethod(type, "length");
    }

    public void nameConstantInLambda(List<Class<?>> types) {
        types.forEach(type -> ReflectionUtils.findMethod(type, "length"));
    }

    public Method nameDynamic(Class<?> type, String name) {
        return ReflectionUtils.findMethod(type, name, Integer.TYPE);
    }

    public void nameDynamicInLambda(List<String> names) {
        names.forEach(name -> ReflectionUtils.findMethod(String.class, name, Integer.TYPE));
    }

    public Field fieldOneBranch(Class<?> type, boolean flag, String name) {
        return ReflectionUtils.findField(type, flag ? "n" : name);
    }

    public Field fieldCastLiteral() {
        return ReflectionUtils.findField(String.class, "value", (Class<?>) (Object) byte[].class);
    }

    public String replaceDirect(String in, String old) {
        return StringUtils.replace(in, old, "fixed");
    }

    public String replaceInLambda(String in) {
        java.util.function.Function<String, String> f = old -> StringUtils.replace(in, old, "fixed");
        return f.apply("a");
    }

    public BiFunction<String, String, String[]> splitRef() {
        return StringUtils::split;
    }

    public String[] delimNoOp(String in, String delim) {
        return StringUtils.delimitedListToStringArray(in, delim, id(","));
    }

    public String[] delimOneBranch(String in, boolean flag, String name) {
        return StringUtils.delimitedListToStringArray(in, flag ? "," : name);
    }

    public String pathCast(Class<?> type) {
        return ClassUtils.addResourcePathToPackagePath(type, (String) (Object) "cfg");
    }
}
