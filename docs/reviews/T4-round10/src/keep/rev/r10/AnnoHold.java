// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;

@Retention(RetentionPolicy.RUNTIME)
@interface NameAnno {
	String value();
}

@NameAnno("rev.r10.lib.AnnoHid")
public class AnnoHold {
	public static void main(String[] args) {
		System.out.println("anno-main");
	}
}
