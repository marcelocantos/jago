package review.advice;

import org.springframework.core.annotation.Order;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;

@Order(1)
@ControllerAdvice
public class HighAdvice {
    @ExceptionHandler(IllegalStateException.class)
    public String onState(IllegalStateException e) { return "high:" + e.getMessage(); }
}
