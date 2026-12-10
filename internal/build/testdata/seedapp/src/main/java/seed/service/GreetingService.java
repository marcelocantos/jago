// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed.service;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import seed.config.Punctuation;

@Service
public class GreetingService {
    private final String greeting;
    private final Punctuation punctuation;

    public GreetingService(@Value("${seed.greeting:Hi}") String greeting, Punctuation punctuation) {
        this.greeting = greeting;
        this.punctuation = punctuation;
    }

    public String greet(String name) {
        return greeting + ", " + name + punctuation.mark();
    }
}
