package rev.seed;

import org.springframework.core.Ordered;

public class OrderRank implements Ordered {
    @Override
    public int getOrder() {
        return 0;
    }
}
