// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

import org.springframework.core.Ordered;
import org.springframework.util.StringUtils;

// Forms is the set of referring instructions javac will emit.
// A correct sweep reports each of these from rev/r9/Forms:
//
//	cast       checkcast StringUtils, and the invokevirtual toString
//	           is kept code only if StringUtils is the receiver type
//	           the walker resolves; the seam type is the requirement
//	test       instanceof StringUtils
//	multi      multianewarray of StringUtils[][]
//	ordered    invokeinterface Ordered.getOrder
//	ref        invokedynamic whose method handle is Class.forName
//	handler    Class.forName in an exception handler
//	switched   Class.forName after a tableswitch (the switch expression)
interface Silent {
	Class<?> load(String name) throws ClassNotFoundException;
}

public class Forms {
	public static StringUtils cast(Object o) {
		return (StringUtils) o;
	}

	public static boolean test(Object o) {
		return o instanceof StringUtils;
	}

	public static StringUtils[][] multi(int a, int b) {
		return new StringUtils[a][b];
	}

	public static int ordered(Ordered o) {
		return o.getOrder();
	}

	public static Class<?> ref(String name) throws ClassNotFoundException {
		Silent s = Class::forName;
		return s.load(name);
	}

	public static void handler() {
		try {
			throw new IllegalStateException("x");
		} catch (RuntimeException e) {
			try {
				Class.forName("java.lang.String");
			} catch (ClassNotFoundException ex) {
				throw new IllegalStateException(ex);
			}
		}
	}

	public static int switched(int n) {
		int v = switch (n) {
			case 1 -> 1;
			case 2 -> 2;
			default -> 0;
		};
		try {
			Class.forName("java.lang.Double");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return v;
	}
}
