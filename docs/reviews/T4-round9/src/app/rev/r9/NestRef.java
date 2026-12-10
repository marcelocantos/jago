// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// Calls InnerHidden, which is packaged only inside a jar that is itself
// inside a nested boot jar. The Spring loader does not open that second
// level. A sweep that recurses into every boot jar will see the class.
public class NestRef {
	public static void main(String[] args) {
		InnerHidden.go();
		System.out.println("nest-ref-ran");
	}
}
