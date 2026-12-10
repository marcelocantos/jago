// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import java.lang.foreign.FunctionDescriptor;
import java.lang.foreign.Linker;
import java.lang.foreign.SymbolLookup;
import java.lang.foreign.ValueLayout;

public class Foreign {
	public static void main(String[] args) {
		Linker linker = Linker.nativeLinker();
		SymbolLookup.loaderLookup();
		try {
			linker.downcallHandle(FunctionDescriptor.ofVoid());
		} catch (Throwable t) {
			System.out.println("downcall " + t.getClass().getName());
		}
		System.out.println("foreign-ran");
	}
}
