package rev.r2lib;

import org.springframework.util.Assert;

// Named only by a generic signature on an application class.
public class SigOnly {
    public static void use() {
        Assert.isTrue(true, "sig-only");
    }
}
