package review.json;

import com.fasterxml.jackson.annotation.JsonAnySetter;
import java.util.LinkedHashMap;
import java.util.Map;

/** @JsonAnySetter is refused. */
public class Bag {
    private String name;
    private Map<String, Object> rest = new LinkedHashMap<>();
    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
    @JsonAnySetter
    public void put(String key, Object value) { rest.put(key, value); }
    public Map<String, Object> getRest() { return rest; }
}
