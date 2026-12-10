// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.boot.loader.launch.PropertiesLauncher;

// No main of its own. java -jar invokes PropertiesLauncher.main.
public class SubProp extends PropertiesLauncher {
	public SubProp() throws Exception {}
}
