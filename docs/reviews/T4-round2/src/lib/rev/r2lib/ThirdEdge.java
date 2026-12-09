package rev.r2lib;

import org.springframework.util.Assert;

// Named only by @Points on NamedByAnnot, which itself is named only by
// an annotation on HostLib.
public class ThirdEdge {
    public static void use() {
        Assert.notNull("third", "third");
    }
}
