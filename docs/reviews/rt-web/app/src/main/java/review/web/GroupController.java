package review.web;

import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Item;
import review.dto.OnCreate;

@RestController
@RequestMapping("/rv/group")
public class GroupController {
    @PostMapping
    public String create(@Validated(OnCreate.class) @RequestBody Item item) {
        return item.getName() == null ? "null" : item.getName();
    }
}
