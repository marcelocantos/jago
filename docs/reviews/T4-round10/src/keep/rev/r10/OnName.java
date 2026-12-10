// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;

// The class named by the string is not a class literal.
@ConditionalOnClass(name = "rev.r10.lib.OnNameHid")
public class OnName {
	public static void main(String[] args) {
		System.out.println("onname-main");
	}
}
