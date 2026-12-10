package review.advice;

import org.springframework.core.annotation.Order;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;

@Order(50)
@ControllerAdvice
public class LowAdvice {
    @ExceptionHandler(IllegalStateException.class)
    public String onState(IllegalStateException e) { return "low:" + e.getMessage(); }
}
