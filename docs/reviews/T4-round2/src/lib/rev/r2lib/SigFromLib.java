package rev.r2lib;

import org.springframework.util.Assert;

// Named only by a generic signature on HostLib.
public class SigFromLib {
    public static void use() {
        Assert.isTrue(true, "sig-from-lib");
    }
}
