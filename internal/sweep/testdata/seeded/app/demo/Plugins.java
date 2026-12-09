package demo;

import org.springframework.context.annotation.Conditional;
import org.springframework.stereotype.Service;
import org.springframework.util.Assert;
import org.springframework.util.StringUtils;

@Service
@Conditional(OnFlag.class)
public class Plugins {
    // Seed 1: a reflective load whose class name is not a constant.
    public Object load(String className) throws Exception {
        Assert.notNull(className, "className");
        return Class.forName(className).getDeclaredConstructor().newInstance();
    }

    // A load whose name is a constant: resolved statically.
    public Class<?> fixed() throws Exception {
        return Class.forName("java.util.ArrayList");
    }

    // The same call on either side of a join: not a constant.
    public Class<?> either(boolean b) throws Exception {
        return Class.forName(b ? "java.util.ArrayList" : "java.util.LinkedList");
    }

    // Seed 3: a framework call no pack models.
    public boolean named(String s) {
        return StringUtils.hasText(s);
    }
}
