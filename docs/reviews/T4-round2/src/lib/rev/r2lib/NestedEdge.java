package rev.r2lib;

import org.springframework.util.Assert;

// Named only as a class literal inside a nested annotation.
public class NestedEdge {
    public static void use() {
        Assert.notNull("nested", "nested");
    }
}
