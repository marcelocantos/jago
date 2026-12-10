package rel;

/** A class compiled for release 21, so a jar that also holds a
 *  release-17 class has a higher major version than that class. */
public class Marker {
    public static int v() {
        return 1;
    }
}
