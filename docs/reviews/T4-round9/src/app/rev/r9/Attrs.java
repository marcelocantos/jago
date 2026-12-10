// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
import java.util.List;

import org.springframework.core.Ordered;
import org.springframework.core.io.Resource;
import org.springframework.rev.Hide;
import org.springframework.rev.Mark;
import org.springframework.util.StringUtils;

// Declaration annotations, a signature, a record component and an
// annotation default. A correct sweep reports each framework type:
//
//	Hide     parameter annotation (CLASS retention, so the invisible
//	         parameter-annotation attribute)
//	Mark     type annotation (RUNTIME retention). javac may also emit a
//	         constant-pool class; the crafted TypeAnn class does not
//	Sig      signature bound Ordered
//	Rec      record component Resource (and the field javac also emits)
//	LocalDef annotation default StringUtils
@Retention(RetentionPolicy.RUNTIME)
@Target(ElementType.TYPE_USE)
@interface LocalMark {
}

public class Attrs {
	public void invisible(@Hide String s) {
	}

	public List<@Mark String> typed(List<@Mark String> in) {
		return in;
	}
}

class Sig<T extends Ordered> {
}

record Rec(Resource resource) {
}

@interface LocalDef {
	Class<?> value() default StringUtils.class;
}
