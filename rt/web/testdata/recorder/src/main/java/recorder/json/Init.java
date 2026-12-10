// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonAnyGetter;
import com.fasterxml.jackson.annotation.JsonIgnore;
import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonPropertyOrder;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * A bean whose default constructor runs field initialisers. What a
 * read leaves in a property the input does not name is what the
 * initialiser put there, so the Go side may construct the bean only
 * through the translated constructor, never from a zero value.
 */
@JsonPropertyOrder({"zeta", "alpha"})
public class Init {
    private String alpha = "a";
    private String zeta = "z";
    private String original = "o";
    private int count = 7;
    private Integer boxed = 5;
    private List<String> tags = new ArrayList<>(List.of("t"));
    private Boolean flag;
    private String secret = "s3cret";
    private Map<String, String> extra = new LinkedHashMap<>();

    public String getAlpha() { return alpha; }
    public void setAlpha(String alpha) { this.alpha = alpha; }
    public String getZeta() { return zeta; }
    public void setZeta(String zeta) { this.zeta = zeta; }
    @JsonProperty("renamed")
    public String getOriginal() { return original; }
    public void setOriginal(String original) { this.original = original; }
    public int getCount() { return count; }
    public void setCount(int count) { this.count = count; }
    public Integer getBoxed() { return boxed; }
    public void setBoxed(Integer boxed) { this.boxed = boxed; }
    public List<String> getTags() { return tags; }
    public void setTags(List<String> tags) { this.tags = tags; }
    public Boolean getFlag() { return flag; }
    public void setFlag(Boolean flag) { this.flag = flag; }
    @JsonIgnore
    public String getSecret() { return secret; }
    public void setSecret(String secret) { this.secret = secret; }
    @JsonAnyGetter
    public Map<String, String> getExtra() { return extra; }
    public void setExtra(Map<String, String> extra) { this.extra = extra; }
}
