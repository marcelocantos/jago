package rev.r3lib;

import org.springframework.util.Assert;

/** Named only by the string in Coincidence.chain. */
public class Chain {
    public void use(Object v) {
        Assert.notNull(v, "chain");
    }
}
