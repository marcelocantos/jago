package review.advice;

import org.springframework.core.annotation.Order;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;
import review.ex.TypeException;
import review.web.MarkedController;

@Order(11)
@ControllerAdvice(assignableTypes = MarkedController.class)
public class TypeAdvice {
    @ExceptionHandler(TypeException.class)
    public String onType(TypeException e) { return "type:" + e.getMessage(); }
}
