package review.advice;

import org.springframework.core.annotation.Order;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;
import review.ex.AnnException;
import review.web.Marked;

@Order(10)
@ControllerAdvice(annotations = Marked.class)
public class AnnAdvice {
    @ExceptionHandler(AnnException.class)
    public String onAnn(AnnException e) { return "ann:" + e.getMessage(); }
}
