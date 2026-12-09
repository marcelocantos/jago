// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

/** Accessor shapes whose property names are not obvious. */
public class Naming {
    private String url;
    private boolean enabled;
    private Boolean verified;
    private String xCoord;
    private int count;
    public String publicField = "pf";
    public transient String transientField = "t";
    public static String staticField = "s";
    String packagePrivate = "pp";

    public String getURL() { return url; }
    public void setURL(String url) { this.url = url; }
    public boolean isEnabled() { return enabled; }
    public void setEnabled(boolean enabled) { this.enabled = enabled; }
    public Boolean getVerified() { return verified; }
    public void setVerified(Boolean verified) { this.verified = verified; }
    public String getxCoord() { return xCoord; }
    public void setxCoord(String xCoord) { this.xCoord = xCoord; }
    public int getCount() { return count; }
    public Naming setCount(int count) { this.count = count; return this; }
    public String get() { return "bare-get"; }
    public String getter() { return "not-a-getter"; }
    public boolean isNotBoolean() { return true; }
    public String isString() { return "not-a-property"; }
}
