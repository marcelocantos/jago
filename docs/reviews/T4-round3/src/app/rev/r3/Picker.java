package rev.r3;

import org.springframework.context.annotation.ImportSelector;
import org.springframework.core.type.AnnotationMetadata;

public class Picker implements ImportSelector {
    @Override
    public String[] selectImports(AnnotationMetadata importingClassMetadata) {
        return new String[] {"rev.r3lib.Chosen"};
    }

    /** A class-name string selectImports does not return. Marker is an application class. */
    public String noise() {
        return "rev.r3.Marker";
    }

    /** Not a class on the class path. */
    public String absent() {
        return "rev.r3lib.DoesNotExist";
    }

    /** Internal name, slash form. The rule keeps dotted names only. */
    public String slashed() {
        return "rev/r3lib/Chosen";
    }

    /** Dots where the class file uses a dollar. */
    public String dottedInner() {
        return "rev.r3lib.Outer.Inner";
    }

    /** The binary name of the inner class. */
    public String dollarInner() {
        return "rev.r3lib.Outer$Inner";
    }

    /** Trailing space, so it is not the class name. */
    public String spaced() {
        return "rev.r3lib.Coincidence ";
    }

    /** A framework type named only by a string. No class literal. */
    public String frameworkOnly() {
        return "org.springframework.util.StringUtils";
    }

    /** Folded concatenation. The bytecode holds the whole name. */
    public String folded() {
        return "rev.r3lib." + "Chain";
    }

    /** Not folded. The prefix is not a class. */
    public String dynamic(String name) {
        return "rev.r3lib." + name;
    }
}
