package rel;

import java.util.LinkedHashSet;

/** `new LinkedHashSet<>(n)`, compiled for release 17, where the
 *  class file calls the constructor. JDK 21 attributes the same
 *  source as LinkedHashSet.newLinkedHashSet(int). */
public class CapSet {
    public static Object make(int n) {
        return new LinkedHashSet<String>(n);
    }
}
