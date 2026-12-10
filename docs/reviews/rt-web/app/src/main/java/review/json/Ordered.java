package review.json;

import com.fasterxml.jackson.annotation.JsonIgnore;
import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonPropertyOrder;
import java.util.LinkedHashMap;
import java.util.Map;

@JsonPropertyOrder({"zeta", "alpha"})
public class Ordered {
    private String alpha = "a";
    private String zeta = "z";
    private String original = "o";
    private String secret = "s3cret";
    private Map<String, String> extra = new LinkedHashMap<>();

    public String getAlpha() { return alpha; }
    public void setAlpha(String alpha) { this.alpha = alpha; }
    public String getZeta() { return zeta; }
    public void setZeta(String zeta) { this.zeta = zeta; }

    @JsonProperty("renamed")
    public String getOriginal() { return original; }
    public void setOriginal(String original) { this.original = original; }

    @JsonIgnore
    public String getSecret() { return secret; }
    public void setSecret(String secret) { this.secret = secret; }

    @com.fasterxml.jackson.annotation.JsonAnyGetter
    public Map<String, String> getExtra() { return extra; }
    public void setExtra(Map<String, String> extra) { this.extra = extra; }
}
