// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r8;

/**
 * Three calls whose targets are compiled against, then left out of the
 * jar. None of the three packages is in the JDK 21 runtime image.
 * sun and bind match the old prefix guess; plain matches nothing.
 */
public class Missing {
    public Object sun(String name) throws Exception {
        return com.sun.notarealpackage.Ghost.enter(name);
    }

    public Object plain(String name) throws Exception {
        return com.example.absent.Ghost.enter(name);
    }

    public Object bind(String name) throws Exception {
        return javax.xml.bind.NotReal.enter(name);
    }
}
