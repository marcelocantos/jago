package rev.r2;

import java.util.ServiceLoader;
import rev.r2lib.HostLib;
import rev.r2lib.LibMarker;

public class AppEntry {
    public static void main(String[] args) {
        HostLib.touch();
    }

    public static ServiceLoader<LibMarker> providers() {
        return ServiceLoader.load(LibMarker.class);
    }
}
