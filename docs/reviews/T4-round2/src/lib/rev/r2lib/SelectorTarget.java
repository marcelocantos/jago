package rev.r2lib;

import org.springframework.util.Assert;

// Named only by the string ImportSelector.selectImports returns.
public class SelectorTarget {
    public static void use() {
        Assert.notNull("selector", "selector");
    }
}
