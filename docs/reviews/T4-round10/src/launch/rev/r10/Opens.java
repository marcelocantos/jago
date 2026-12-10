// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import java.lang.reflect.Field;

public class Opens {
	public static void main(String[] args) throws Exception {
		Field f = String.class.getDeclaredField("value");
		f.setAccessible(true);
		System.out.println("opens-ok " + f.getName());
	}
}
