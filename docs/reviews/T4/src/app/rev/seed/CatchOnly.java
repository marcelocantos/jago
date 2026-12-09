package rev.seed;

import org.springframework.beans.factory.BeanCreationNotAllowedException;

public class CatchOnly {
    public void onlyCatch(Runnable body) {
        try {
            body.run();
        } catch (BeanCreationNotAllowedException ignored) {
            // The framework type appears only as a catch type.
        }
    }
}
