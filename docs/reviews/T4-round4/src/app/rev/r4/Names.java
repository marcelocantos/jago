package rev.r4;

import java.awt.datatransfer.DataFlavor;
import java.util.Locale;
import java.util.ResourceBundle;
import java.util.spi.AbstractResourceBundleProvider;
import javax.swing.UIManager;

/**
 * Other JDK methods that load a class from a caller-supplied name.
 * Bundles.getBundle loads the base name as a class when the provider
 * format includes java.class.
 */
public class Names {
    public void lookAndFeel(String className) throws Exception {
        UIManager.setLookAndFeel(className);
    }

    public DataFlavor flavor(String mimeType) throws Exception {
        return new DataFlavor(mimeType);
    }

    public static class Bundles extends AbstractResourceBundleProvider {
        public ResourceBundle load(Locale locale) {
            return getBundle("rev.r4.Messages", locale);
        }
    }
}
