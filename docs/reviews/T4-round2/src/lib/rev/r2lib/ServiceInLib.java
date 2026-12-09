package rev.r2lib;

import org.springframework.util.Assert;

// Named only by META-INF/services inside the dependency jar.
public class ServiceInLib implements LibMarker {
    public static void use() {
        Assert.notNull("service", "service");
    }
}
