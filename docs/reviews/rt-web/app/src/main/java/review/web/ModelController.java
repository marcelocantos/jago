package review.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.ModelAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Item;

@RestController
@RequestMapping("/rv/model")
public class ModelController {
    @GetMapping
    public String model(@ModelAttribute Item item) {
        return item.getName() == null ? "null" : item.getName();
    }
}
