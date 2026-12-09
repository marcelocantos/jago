package rev.r2;

import org.springframework.context.annotation.ImportSelector;
import org.springframework.core.type.AnnotationMetadata;

public class Picker implements ImportSelector {
    @Override
    public String[] selectImports(AnnotationMetadata importingClassMetadata) {
        return new String[] {"rev.r2lib.SelectorTarget"};
    }

    // A class-name string that selectImports does not return.
    public String noise() {
        return "rev.r2.Marker";
    }

    // Not a class on the class path, so it must not be recorded.
    public String absent() {
        return "rev.r2lib.DoesNotExist";
    }

    // Built at run time. The prefix is not itself a class name.
    public String dynamic(String name) {
        return "rev.r2lib." + name;
    }
}
