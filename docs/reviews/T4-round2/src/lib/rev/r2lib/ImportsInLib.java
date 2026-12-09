package rev.r2lib;

import org.springframework.util.Assert;

// Named only by META-INF/spring/*.imports inside the dependency jar.
public class ImportsInLib {
    public static void boot() {
        Assert.isTrue(true, "imports-in-lib");
    }
}
