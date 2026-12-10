package review.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.ex.AnnException;
import review.ex.TypeException;

@Marked
@RestController
@RequestMapping("/rv/marked")
public class MarkedController {
    @GetMapping("/ann")
    public void ann() { throw new AnnException("marked"); }

    @GetMapping("/type")
    public void type() { throw new TypeException("marked"); }
}
