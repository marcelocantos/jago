// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonAlias;
import com.fasterxml.jackson.annotation.JsonIgnore;
import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonPropertyOrder;
import java.util.List;
import java.util.Map;
import java.util.Optional;

@JsonPropertyOrder({"zeta", "alpha"})
@JsonIgnoreProperties({"dropped", "alsoDropped"})
public class Annotated {
    private String alpha;
    private String zeta;
    @JsonProperty("renamed")
    private String original;
    @JsonIgnore
    private String secret = "s3cret";
    private String dropped = "gone";
    @JsonProperty(access = JsonProperty.Access.READ_ONLY)
    private String readOnly = "ro";
    @JsonProperty(access = JsonProperty.Access.WRITE_ONLY)
    private String writeOnly;
    @JsonAlias({"aka", "alias"})
    private String aliased;
    @JsonInclude(JsonInclude.Include.NON_NULL)
    private String nonNull;
    @JsonInclude(JsonInclude.Include.NON_EMPTY)
    private String nonEmptyString;
    @JsonInclude(JsonInclude.Include.NON_EMPTY)
    private List<String> nonEmptyList;
    @JsonInclude(JsonInclude.Include.NON_EMPTY)
    private Map<String, String> nonEmptyMap;
    @JsonInclude(JsonInclude.Include.NON_ABSENT)
    private Optional<String> nonAbsent;
    @JsonInclude(JsonInclude.Include.NON_DEFAULT)
    private int nonDefaultInt;
    @JsonInclude(JsonInclude.Include.NON_DEFAULT)
    private Boolean nonDefaultBool;
    @JsonInclude(JsonInclude.Include.ALWAYS)
    private String always;
    @JsonInclude(content = JsonInclude.Include.NON_NULL)
    private Map<String, String> noNullValues;

    public String getAlpha() { return alpha; }
    public void setAlpha(String v) { alpha = v; }
    public String getZeta() { return zeta; }
    public void setZeta(String v) { zeta = v; }
    public String getOriginal() { return original; }
    public void setOriginal(String v) { original = v; }
    public String getSecret() { return secret; }
    public void setSecret(String v) { secret = v; }
    public String getDropped() { return dropped; }
    public void setDropped(String v) { dropped = v; }
    public String getReadOnly() { return readOnly; }
    public void setReadOnly(String v) { readOnly = v; }
    public String getWriteOnly() { return writeOnly; }
    public void setWriteOnly(String v) { writeOnly = v; }
    public String getAliased() { return aliased; }
    public void setAliased(String v) { aliased = v; }
    public String getNonNull() { return nonNull; }
    public void setNonNull(String v) { nonNull = v; }
    public String getNonEmptyString() { return nonEmptyString; }
    public void setNonEmptyString(String v) { nonEmptyString = v; }
    public List<String> getNonEmptyList() { return nonEmptyList; }
    public void setNonEmptyList(List<String> v) { nonEmptyList = v; }
    public Map<String, String> getNonEmptyMap() { return nonEmptyMap; }
    public void setNonEmptyMap(Map<String, String> v) { nonEmptyMap = v; }
    public Optional<String> getNonAbsent() { return nonAbsent; }
    public void setNonAbsent(Optional<String> v) { nonAbsent = v; }
    public int getNonDefaultInt() { return nonDefaultInt; }
    public void setNonDefaultInt(int v) { nonDefaultInt = v; }
    public Boolean getNonDefaultBool() { return nonDefaultBool; }
    public void setNonDefaultBool(Boolean v) { nonDefaultBool = v; }
    public String getAlways() { return always; }
    public void setAlways(String v) { always = v; }
    public Map<String, String> getNoNullValues() { return noNullValues; }
    public void setNoNullValues(Map<String, String> v) { noNullValues = v; }

    /** A computed, getter-only property. */
    public String getComputed() { return alpha + "/" + zeta; }

    /** A setter-only property. */
    public void setIngest(String v) { this.alpha = "ingested:" + v; }
}
