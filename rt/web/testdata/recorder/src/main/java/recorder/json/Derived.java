// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;


public class Derived extends Base {
    private String extra;
    private boolean flagged;

    public String getExtra() { return extra; }
    public void setExtra(String extra) { this.extra = extra; }
    public boolean isFlagged() { return flagged; }
    public void setFlagged(boolean flagged) { this.flagged = flagged; }
}
