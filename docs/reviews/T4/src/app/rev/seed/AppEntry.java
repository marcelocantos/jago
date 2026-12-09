package rev.seed;

import rev.lib.Helper;

public class AppEntry {
    public Class<?> useLib(String name) throws Exception {
        return Helper.load(name);
    }
}
