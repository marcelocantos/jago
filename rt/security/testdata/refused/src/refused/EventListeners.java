// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package refused;

import org.springframework.context.ApplicationListener;
import org.springframework.context.event.EventListener;
import org.springframework.security.authentication.event.AbstractAuthenticationEvent;
import org.springframework.security.authentication.event.AuthenticationFailureBadCredentialsEvent;
import org.springframework.security.authentication.event.AuthenticationSuccessEvent;

/**
 * Application listeners for Spring Security's authentication events, as
 * reitti's LoginAttemptService has: refused at translation (the event
 * types are not modelled), since no wiring delivers the events
 * (ConfigurationArgs.EventPublisher is not set by the generator).
 */
public class EventListeners {
    @EventListener
    public void onSuccess(AuthenticationSuccessEvent event) {
        event.getAuthentication();
    }

    @EventListener
    public void onFailure(AuthenticationFailureBadCredentialsEvent event) {
        event.getException();
    }

    public static class Every implements ApplicationListener<AbstractAuthenticationEvent> {
        @Override
        public void onApplicationEvent(AbstractAuthenticationEvent event) {
            event.getAuthentication();
        }
    }
}
