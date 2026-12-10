// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import java.util.ServiceLoader;

public class SvcUse {
	public static void main(String[] args) {
		for (Marker m : ServiceLoader.load(Marker.class)) {
			System.out.println("SERVICE " + m.getClass().getName() + " " + m.name());
		}
	}
}
