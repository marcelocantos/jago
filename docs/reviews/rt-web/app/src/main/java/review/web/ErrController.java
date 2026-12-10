package review.web;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.web.ErrorResponseException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;
import review.ex.BaseException;
import review.ex.BoomException;
import review.ex.ChildException;
import review.ex.GoneException;
import review.ex.PkgException;
import review.ex.StatusException;

@RestController
@RequestMapping("/rv/err")
public class ErrController {
    @GetMapping("/runtime")
    public void runtime() { throw new ArithmeticException("div"); }

    @GetMapping("/runtime-empty")
    public void runtimeEmpty() { throw new ArithmeticException(); }

    @GetMapping("/state")
    public void state() { throw new IllegalStateException("boom"); }

    @GetMapping("/npe")
    public void npe() { throw new NullPointerException("missing"); }

    @GetMapping("/checked")
    public void checked() throws java.io.IOException { throw new java.io.IOException("disk"); }

    @GetMapping("/child")
    public void child() { throw new ChildException("kid"); }

    @GetMapping("/base")
    public void base() { throw new BaseException("parent"); }

    @GetMapping("/wrapped")
    public void wrapped() { throw new IllegalArgumentException(new ChildException("inner")); }

    @GetMapping("/deep")
    public void deep() { throw new RuntimeException(new IllegalStateException(new ChildException("deep"))); }

    @GetMapping("/status")
    public void status() { throw new StatusException("nope"); }

    @GetMapping("/gone")
    public void gone() { throw new GoneException(); }

    @GetMapping("/rse")
    public void rse() { throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "because"); }

    @GetMapping("/rse-plain")
    public void rsePlain() { throw new ResponseStatusException(HttpStatus.BAD_REQUEST); }

    @GetMapping("/rse-unauth")
    public void rseUnauth() { throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "nope"); }

    @GetMapping("/problem-throw")
    public void problemThrow() {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.UNPROCESSABLE_ENTITY, "nope");
        pd.setTitle("Unprocessable");
        pd.setProperty("extra", "x");
        throw new ErrorResponseException(HttpStatus.UNPROCESSABLE_ENTITY, pd, null);
    }

    @GetMapping("/pkg")
    public void pkg() { throw new PkgException("pkg"); }

    @GetMapping("/boom")
    public void boom() { throw new BoomException("blast"); }

    @GetMapping("/type")
    public void typeHere() { throw new review.ex.TypeException("not-marked"); }

    @ExceptionHandler(ChildException.class)
    public String onChild(ChildException e) { return "child:" + e.getMessage(); }

    @ExceptionHandler(BaseException.class)
    public String onBase(BaseException e) { return "base:" + e.getMessage(); }

    @ExceptionHandler(BoomException.class)
    public String onBoom(BoomException e) { throw new IllegalStateException("from-handler"); }

    @ResponseStatus(HttpStatus.ACCEPTED)
    @GetMapping("/void-accepted")
    public void voidAccepted() { }
}
