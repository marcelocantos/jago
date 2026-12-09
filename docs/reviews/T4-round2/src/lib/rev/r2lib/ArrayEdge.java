package rev.r2lib;

import org.springframework.util.Assert;

// Named only as an element of an annotation array on an application class.
public class ArrayEdge {
    public static void use() {
        Assert.notNull("array", "array");
    }
}
