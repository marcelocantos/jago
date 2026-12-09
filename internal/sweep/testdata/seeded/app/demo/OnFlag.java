package demo;

import org.springframework.context.annotation.Condition;

// Seed 2: a custom condition, which reads configuration at the
// definition phase.
public class OnFlag implements Condition {
    @Override
    public boolean matches(Object context, Object metadata) {
        return Boolean.getBoolean("demo.flag");
    }
}
