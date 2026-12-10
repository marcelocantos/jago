package review.advice;

import org.springframework.core.annotation.Order;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;

@Order(1000)
@ControllerAdvice(basePackages = "review.broad")
public class BroadAdvice {
    @ExceptionHandler(Exception.class)
    public String onAny(Exception e) { return "broad:" + e.getClass().getSimpleName(); }
}
