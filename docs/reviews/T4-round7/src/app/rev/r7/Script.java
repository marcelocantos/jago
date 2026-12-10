// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r7;

import netscape.javascript.JSObject;

/** Exported JDK type. eval and call run a string as script. */
public class Script {
    public Object eval(JSObject js) {
        return js.eval("1+1");
    }

    public Object call(JSObject js) {
        return js.call("fn", new Object[] {"a"});
    }
}
