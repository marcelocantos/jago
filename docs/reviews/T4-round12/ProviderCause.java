import java.util.ServiceLoader;
import rev.r11.lib.Marker;

class ProviderCause {
    public static void main(String[] args) {
        try {
            ServiceLoader.load(Marker.class).findFirst();
        } catch (java.util.ServiceConfigurationError ex) {
            for (Throwable cause = ex; cause != null; cause = cause.getCause()) {
                System.out.println(cause);
            }
        }
    }
}
