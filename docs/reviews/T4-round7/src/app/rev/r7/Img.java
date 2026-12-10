// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r7;

import com.sun.imageio.plugins.common.I18NImpl;

/** getString Class.forName's its first argument, then reads that class's resource. */
public class Img extends I18NImpl {
    public String go() {
        return getString("com.sun.imageio.plugins.common.I18N", "foo", "bar");
    }
}
