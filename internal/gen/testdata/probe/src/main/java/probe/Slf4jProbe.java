// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package probe;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

/** Every member packs/models/slf4j.yaml models, called once. */
public class Slf4jProbe {
    private static final Logger BY_NAME = LoggerFactory.getLogger("probe.byName");

    public String run(Object a, Object b, Throwable t) {
        Logger log = LoggerFactory.getLogger(Slf4jProbe.class);
        Object[] many = {a, b, "c"};
        StringBuilder sb = new StringBuilder(log.getName()).append(BY_NAME.getName());
        sb.append(log.isTraceEnabled()).append(log.isDebugEnabled()).append(log.isInfoEnabled()).append(log.isWarnEnabled()).append(log.isErrorEnabled());
        log.trace("t");
        log.trace("t {}", a);
        log.trace("t {} {}", a, b);
        log.trace("t {} {} {}", many);
        log.trace("t", t);
        log.debug("d");
        log.debug("d {}", a);
        log.debug("d {} {}", a, b);
        log.debug("d {} {} {}", many);
        log.debug("d", t);
        log.info("i");
        log.info("i {}", a);
        log.info("i {} {}", a, b);
        log.info("i {} {} {}", many);
        log.info("i", t);
        log.warn("w");
        log.warn("w {}", a);
        log.warn("w {} {}", a, b);
        log.warn("w {} {} {}", many);
        log.warn("w", t);
        log.error("e");
        log.error("e {}", a);
        log.error("e {} {}", a, b);
        log.error("e {} {} {}", many);
        log.error("e", t);
        return sb.toString();
    }
}
