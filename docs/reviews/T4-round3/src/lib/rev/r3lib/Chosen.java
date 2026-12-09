package rev.r3lib;

import org.springframework.util.Assert;

/** Named by Picker.selectImports. Its framework call must be swept. */
public class Chosen {
    public void use(Object v) {
        Assert.notNull(v, "chosen");
    }
}
