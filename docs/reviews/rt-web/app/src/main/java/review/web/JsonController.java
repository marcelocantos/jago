package review.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.json.Node;

@RestController
@RequestMapping("/rv/json")
public class JsonController {
    @GetMapping("/cycle")
    public Node cycle() {
        Node n = new Node();
        n.setName("a");
        n.setSelf(n);
        return n;
    }
}
