package rev.r2;

import java.util.List;
import org.springframework.core.io.Resource;
import rev.r2lib.SigOnly;

public class SigHost {
    private List<SigOnly> field;

    public void take(List<SigOnly> items) {}

    public List<Resource> frameworkOnlyInSignature() {
        return null;
    }
}
