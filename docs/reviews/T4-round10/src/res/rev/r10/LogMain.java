// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.slf4j.LoggerFactory;

public class LogMain {
	public static void main(String[] args) {
		LoggerFactory.getLogger(LogMain.class).info("hello");
		System.out.println("log-main");
	}
}
