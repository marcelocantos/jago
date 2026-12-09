package rev.r2lib;

import org.springframework.util.Assert;

// Named only as an element of @Many on HostLib.
public class LibArrayEdge {
    public static void use() {
        Assert.notNull("lib-array", "lib-array");
    }
}
