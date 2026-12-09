package rev.r3lib;

import org.springframework.util.Assert;

/**
 * Named only by a string constant that is not a selector return.
 * The string inside chain names Chain and nothing else does.
 */
public class Coincidence {
    public void use(boolean flag) {
        Assert.isTrue(flag, "coincidence");
    }

    public String chain() {
        return "rev.r3lib.Chain";
    }
}
