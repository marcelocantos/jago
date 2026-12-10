// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

import org.springframework.rev.ReviewFace;

// invokespecial of a superinterface default method. ReviewFace lives in
// a dependency jar under a framework prefix, so it is not kept code.
// A correct sweep reports an open seam member
// org/springframework/rev/ReviewFace.go()V at SuperCall.go.
// The Class.forName inside the default method is framework code, which
// the sweep does not walk; the seam member is the report.
public class SuperCall implements ReviewFace {
	@Override
	public void go() {
		ReviewFace.super.go();
	}
}
