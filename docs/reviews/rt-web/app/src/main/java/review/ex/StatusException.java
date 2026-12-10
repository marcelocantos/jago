package review.ex;

import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.ResponseStatus;

@ResponseStatus(value = HttpStatus.CONFLICT, reason = "conflicted")
public class StatusException extends RuntimeException {
    public StatusException(String message) { super(message); }
}
