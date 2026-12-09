package rev.r2lib;

import java.util.List;
import org.springframework.context.annotation.Conditional;

@Conditional(NamedByAnnot.class)
@Many({LibArrayEdge.class})
public class HostLib {
    public static void touch() {}

    public List<SigFromLib> refs() {
        return null;
    }
}
