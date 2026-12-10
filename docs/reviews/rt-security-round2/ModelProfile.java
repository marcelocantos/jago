package recorder.config;

import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Profile;

@Configuration
@Profile("review-model")
@Import({probe.ReviewChains.class, probe.ReviewController.class})
public class ModelProfile {}
