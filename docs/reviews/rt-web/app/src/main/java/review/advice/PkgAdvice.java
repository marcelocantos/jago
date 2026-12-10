package review.advice;

import org.springframework.core.annotation.Order;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;
import review.ex.PkgException;

@Order(12)
@ControllerAdvice(basePackages = "review.web")
public class PkgAdvice {
    @ExceptionHandler(PkgException.class)
    public String onPkg(PkgException e) { return "pkg:" + e.getMessage(); }
}
