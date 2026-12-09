package rev.lib;

import org.springframework.util.Assert;

public final class Helper {
    private Helper() {}

    public static Class<?> load(String name) throws Exception {
        Assert.notNull(name, "name");
        return Class.forName(name);
    }
}
