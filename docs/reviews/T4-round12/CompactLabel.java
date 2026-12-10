package presentation;

import org.springframework.util.StringUtils;

public class CompactLabel {
    @Override public String toString() {
        return StringUtils.trimAllWhitespace("Pine Apple");
    }
}
