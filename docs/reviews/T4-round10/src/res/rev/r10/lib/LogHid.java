// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

import ch.qos.logback.core.AppenderBase;
import ch.qos.logback.classic.spi.ILoggingEvent;

public class LogHid extends AppenderBase<ILoggingEvent> {
	static {
		try {
			Class.forName("java.lang.Long");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("LOG-INIT");
	}

	protected void append(ILoggingEvent event) {}
}
