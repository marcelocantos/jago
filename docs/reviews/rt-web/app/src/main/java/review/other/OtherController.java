package review.other;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.ex.PkgException;

@RestController
@RequestMapping("/rv/other")
public class OtherController {
    @GetMapping("/pkg")
    public void pkg() { throw new PkgException("other"); }
}
