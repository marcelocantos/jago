package review3;

import java.math.BigDecimal;
import java.util.LinkedHashMap;
import java.util.Map;
import com.fasterxml.jackson.annotation.*;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.*;

@RestController @Profile("extra")
public class Shapes {
    public static class Bag {
        public String label;
        private final Map<String,Object> extras = new LinkedHashMap<>();
        @JsonAnySetter public void put(String k,Object v) { extras.put(k,v); }
        @JsonAnyGetter public Map<String,Object> rest() { return extras; }
    }
    public static class Flat { @JsonUnwrapped public Part detail; }
    public static class Part { public String title; }

    @JsonTypeInfo(use=JsonTypeInfo.Id.NAME,property="kind")
    @JsonSubTypes(@JsonSubTypes.Type(value=Print.class,name="print"))
    public static abstract class Medium {}
    public static class Print extends Medium {public String edition;}

    public interface Summary {}
    public static class Viewed {
        @JsonView(Summary.class) public String caption = "hello";
        public String detail = "private edition";
    }
    public static class Code {
        private final String code;
        @JsonCreator(mode=JsonCreator.Mode.DELEGATING) public Code(String v) {code="id-"+v;}
        @JsonValue public String value() {return code;}
    }
    @GetMapping("/view") @JsonView(Summary.class) public Viewed viewed() {return new Viewed();}
    @PostMapping("/bag") public Bag bag(@RequestBody Bag v) {return v;}
    @PostMapping("/flat") public Flat flat(@RequestBody Flat v) {return v;}
    @PostMapping("/medium") public Medium medium(@RequestBody Medium v) {return v;}
    @PostMapping("/code") public Code code(@RequestBody Code v) {return v;}
}
