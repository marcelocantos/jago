// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed;

import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import org.springframework.boot.ApplicationRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.scheduling.annotation.EnableScheduling;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.scheduling.config.ScheduledTaskHolder;

@Configuration
@EnableScheduling
public class ScheduledConfig {
    // Fire immediately, then leave the JVM time to finish the witness.
    private static final long DAY = 86_400_000L;

    @Retention(RetentionPolicy.RUNTIME)
    @Scheduled(fixedDelay = DAY)
    public @interface Daily {}

    public static class Jobs implements ApplicationRunner {
        private final CountDownLatch repeatedCalls = new CountDownLatch(2);
        private final CountDownLatch composedCall = new CountDownLatch(1);
        private volatile boolean unexpected;

        @Scheduled(fixedDelay = DAY)
        @Scheduled(fixedRate = DAY)
        public void repeated() { repeatedCalls.countDown(); }

        public void repeated(String ignored) { unexpected = true; }

        @Daily
        public void composed() { composedCall.countDown(); }

        @Scheduled(cron = "-")
        public void disabled() { unexpected = true; }

        @Override
        public void run(org.springframework.boot.ApplicationArguments args) throws InterruptedException {
            if (!repeatedCalls.await(30, TimeUnit.SECONDS)
                    || !composedCall.await(30, TimeUnit.SECONDS) || unexpected) {
                throw new IllegalStateException("wrong scheduled method dispatch");
            }
        }
    }

    @Bean @Profile("jobs")
    Jobs jobs() { return new Jobs(); }

    @Bean @Profile("opaque")
    ScheduledTaskHolder customHolder() {
        return () -> { throw new AssertionError("witness called application task holder"); };
    }
}
