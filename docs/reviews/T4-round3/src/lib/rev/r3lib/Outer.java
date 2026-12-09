package rev.r3lib;

import org.springframework.util.Assert;

public class Outer {
    public static class Inner {
        public void use(Object v) {
            Assert.notNull(v, "inner");
        }
    }
}
