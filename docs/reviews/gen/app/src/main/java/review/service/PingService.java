// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.service;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

import review.config.Mark;

@Service
public class PingService {
    private final String greeting;
    private final Mark mark;

    public PingService(@Value("${review.greeting:Hi}") String greeting, Mark mark) {
        this.greeting = greeting;
        this.mark = mark;
    }

    public String ping(String name) {
        return greeting + ", " + name + mark.text();
    }
}
