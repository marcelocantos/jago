package recorder.config;

import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Profile;

@Configuration
@Profile("review-cookie")
@Import(probe.ReviewChains.class)
public class CookieProfile {}
