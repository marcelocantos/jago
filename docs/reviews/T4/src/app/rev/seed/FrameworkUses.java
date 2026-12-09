package rev.seed;

import java.util.function.Function;
import java.util.function.Predicate;
import java.util.function.Supplier;
import org.springframework.util.Assert;
import org.springframework.util.ClassUtils;
import org.springframework.util.StringUtils;

public class FrameworkUses {
    public boolean text(String s) {
        return StringUtils.hasText(s);
    }

    public Predicate<String> textLambda() {
        return s -> StringUtils.hasText(s);
    }

    public Function<String, String> trimRef() {
        return StringUtils::trimWhitespace;
    }

    public Class<?> dynamicForName(String name, ClassLoader loader) throws Exception {
        return ClassUtils.forName(name, loader);
    }

    public Class<?> constResolve(ClassLoader loader) {
        return ClassUtils.resolveClassName("java.lang.String", loader);
    }

    public boolean present(String name, ClassLoader loader) {
        return ClassUtils.isPresent(name, loader);
    }

    public void assertTrue() {
        Assert.isTrue(true, "review");
    }

    public void assertNotNullSupplier(Object value) {
        Assert.notNull(value, () -> "review");
    }
}
