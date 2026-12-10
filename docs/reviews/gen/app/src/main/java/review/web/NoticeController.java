// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.web;

import org.springframework.context.MessageSource;
import org.springframework.context.i18n.LocaleContextHolder;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/** Uses MessageSource, a framework type no pack models. */
@RestController
public class NoticeController {
    private final MessageSource messages;

    public NoticeController(MessageSource messages) {
        this.messages = messages;
    }

    @GetMapping("/notice")
    public String notice() {
        return messages.getMessage("review.notice", null, "fallback-notice", LocaleContextHolder.getLocale());
    }
}
