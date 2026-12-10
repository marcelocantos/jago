# The pilot's three operations: what stands between them and Go

Measured on 10 December 2026 with `jago closure` on reitti's built jar
(`corpus/corpus.yaml`, pinned revision; Spring Boot 4.1, Java 25), with
the packs as they stand at this commit. Regenerate with
`jago closure <reitti-app.jar>`; the operations are those of
[../../corpus/pilot-operations.md](../../corpus/pilot-operations.md).

The closure of an operation is every method of the application that
can run when it is served, including what Spring weaves around the
handler (filters, security configuration, advice, converters,
listeners) under any configuration. A blocker is a framework type or
member in that closure that no pack models, or a JVM primitive the
sweep could not resolve. This is before the region stage of
`jago build`, which removes beans that no reference configuration
registers; that stage needs a witness boot of reitti, which has not
been run.

Across all 295 operations of the service none closes; the smallest
closure has 45 blockers.

## `POST /settings/users`

Handler `com.dedicatedcode.reitti.controller.settings.UserSettingsController`. 2256 methods in 374 classes; 95 blockers; transactional: true.

| Framework | Blockers |
|---|---|
| spring-security | 26 |
| spring-framework | 19 |
| spring-web | 13 |
| jakarta-ee | 11 |
| spring-boot | 8 |
| spring-data | 8 |
| jackson | 6 |
| logging | 2 |
| jvm-primitive | 1 |
| migration | 1 |

## `POST /settings/users/{userId}/delete`

Handler `com.dedicatedcode.reitti.controller.settings.UserSettingsController`. 2272 methods in 374 classes; 93 blockers; transactional: true.

| Framework | Blockers |
|---|---|
| spring-security | 26 |
| spring-framework | 18 |
| spring-web | 12 |
| jakarta-ee | 11 |
| spring-boot | 8 |
| spring-data | 8 |
| jackson | 6 |
| logging | 2 |
| jvm-primitive | 1 |
| migration | 1 |

## `GET /api/v1/visits`

Handler `com.dedicatedcode.reitti.controller.api.ProcessedVisitApiController`. 2308 methods in 383 classes; 94 blockers; transactional: true.

| Framework | Blockers |
|---|---|
| spring-security | 26 |
| spring-framework | 18 |
| spring-web | 13 |
| jakarta-ee | 11 |
| spring-boot | 8 |
| spring-data | 8 |
| jackson | 6 |
| logging | 2 |
| jvm-primitive | 1 |
| migration | 1 |

## Blockers common to all three (93)

These come from code Spring runs around every request of this service, not from the handlers.

- **jackson**: `tools.jackson.core.JacksonException`, `tools.jackson.core.type.TypeReference`, `tools.jackson.databind.JsonNode`, `tools.jackson.databind.ObjectMapper`, `tools.jackson.databind.node.ArrayNode`, `tools.jackson.databind.node.ObjectNode`
- **jakarta-ee**: `jakarta.servlet.http.HttpServletRequest.getAttribute`, `jakarta.servlet.http.HttpServletRequest.getCookies`, `jakarta.servlet.http.HttpServletRequest.getSession`, `jakarta.servlet.Filter`, `jakarta.servlet.FilterChain`, `jakarta.servlet.ServletException`, `jakarta.servlet.ServletRequest`, `jakarta.servlet.ServletResponse`, `jakarta.servlet.http.Cookie`, `jakarta.servlet.http.HttpServletResponse`, `jakarta.servlet.http.HttpSession`
- **jvm-primitive**: `java.lang.ClassLoader.getResourceAsStream`
- **logging**: `org.apache.logging.log4j.LogManager`, `org.apache.logging.log4j.Logger`
- **migration**: `org.flywaydb.core.api.configuration.FluentConfiguration`
- **spring-boot**: `org.springframework.boot.cache.autoconfigure.RedisCacheManagerBuilderCustomizer`, `org.springframework.boot.context.event.ApplicationReadyEvent`, `org.springframework.boot.context.properties.EnableConfigurationProperties`, `org.springframework.boot.flyway.autoconfigure.FlywayConfigurationCustomizer`, `org.springframework.boot.quartz.autoconfigure.SchedulerFactoryBeanCustomizer`, `org.springframework.boot.security.oauth2.client.autoconfigure.OAuth2ClientProperties`, `org.springframework.boot.security.oauth2.client.autoconfigure.OAuth2ClientPropertiesMapper`, `org.springframework.boot.webmvc.error.ErrorController`
- **spring-data**: `org.springframework.data.redis.cache.BatchStrategies`, `org.springframework.data.redis.cache.RedisCacheManager$RedisCacheManagerBuilder`, `org.springframework.data.redis.cache.RedisCacheWriter`, `org.springframework.data.redis.cache.RedisCacheWriter$RedisCacheWriterConfigurer`, `org.springframework.data.redis.connection.RedisConnectionFactory`, `org.springframework.data.redis.connection.RedisPassword`, `org.springframework.data.redis.connection.RedisSocketConfiguration`, `org.springframework.data.redis.connection.lettuce.LettuceConnectionFactory`
- **spring-framework**: `org.springframework.beans.factory.ObjectProvider`, `org.springframework.beans.factory.config.AutowireCapableBeanFactory`, `org.springframework.cache.Cache`, `org.springframework.cache.CacheManager`, `org.springframework.cache.annotation.CacheEvict`, `org.springframework.cache.annotation.Cacheable`, `org.springframework.cache.annotation.EnableCaching`, `org.springframework.context.ApplicationContext`, `org.springframework.context.ApplicationListener`, `org.springframework.context.MessageSource`, `org.springframework.context.SmartLifecycle`, `org.springframework.context.i18n.LocaleContextHolder`, `org.springframework.core.task.TaskExecutor`, `org.springframework.scheduling.annotation.EnableScheduling`, `org.springframework.scheduling.concurrent.ThreadPoolTaskExecutor`, `org.springframework.scheduling.quartz.SchedulerFactoryBean`, `org.springframework.scheduling.quartz.SpringBeanJobFactory`, `org.springframework.util.StringUtils`
- **spring-security**: `org.springframework.security.config.annotation.web.builders.HttpSecurity.oauth2Client`, `org.springframework.security.config.annotation.web.builders.HttpSecurity.oauth2Login`, `org.springframework.security.config.annotation.web.builders.HttpSecurity.oidcLogout`, `org.springframework.security.config.annotation.web.builders.HttpSecurity.rememberMe`, `org.springframework.security.config.annotation.web.configurers.FormLoginConfigurer.loginPage`, `org.springframework.security.config.annotation.web.configurers.FormLoginConfigurer.successHandler`, `org.springframework.security.web.csrf.CsrfTokenRepository.saveToken`, `org.springframework.security.config.annotation.web.configurers.AbstractAuthenticationFilterConfigurer`, `org.springframework.security.config.annotation.web.configurers.RememberMeConfigurer`, `org.springframework.security.config.annotation.web.configurers.oauth2.client.OAuth2LoginConfigurer`, `org.springframework.security.config.annotation.web.configurers.oauth2.client.OAuth2LoginConfigurer$UserInfoEndpointConfig`, `org.springframework.security.config.annotation.web.configurers.oauth2.client.OidcLogoutConfigurer`, `org.springframework.security.oauth2.client.oidc.userinfo.OidcUserRequest`, `org.springframework.security.oauth2.client.oidc.userinfo.OidcUserService`, `org.springframework.security.oauth2.client.registration.InMemoryClientRegistrationRepository`, `org.springframework.security.oauth2.client.userinfo.OAuth2UserService`, `org.springframework.security.oauth2.core.OAuth2AuthenticationException`, `org.springframework.security.oauth2.core.OAuth2Error`, `org.springframework.security.oauth2.core.oidc.OidcIdToken`, `org.springframework.security.oauth2.core.oidc.OidcUserInfo`, `org.springframework.security.oauth2.core.oidc.user.OidcUser`, `org.springframework.security.web.authentication.AuthenticationSuccessHandler`, `org.springframework.security.web.authentication.rememberme.InvalidCookieException`, `org.springframework.security.web.authentication.rememberme.TokenBasedRememberMeServices`, `org.springframework.security.web.servlet.util.matcher.PathPatternRequestMatcher`, `org.springframework.security.web.servlet.util.matcher.PathPatternRequestMatcher$Builder`
- **spring-web**: `org.springframework.http.HttpEntity`, `org.springframework.http.HttpMethod`, `org.springframework.ui.Model`, `org.springframework.web.bind.annotation.ModelAttribute`, `org.springframework.web.client.RestClientException`, `org.springframework.web.client.RestTemplate`, `org.springframework.web.servlet.LocaleResolver`, `org.springframework.web.servlet.config.annotation.WebMvcConfigurer`, `org.springframework.web.servlet.i18n.CookieLocaleResolver`, `org.springframework.web.servlet.mvc.method.annotation.ResponseBodyEmitter`, `org.springframework.web.servlet.mvc.method.annotation.SseEmitter`, `org.springframework.web.servlet.mvc.method.annotation.SseEmitter$SseEventBuilder`

## Only in `POST /settings/users` (2)

- spring-framework: `org.springframework.core.io.ClassPathResource`
- spring-web: `org.springframework.web.multipart.MultipartFile`

## Only in `POST /settings/users/{userId}/delete` (0)

None.

## Only in `GET /api/v1/visits` (1)

- spring-web: `org.springframework.web.server.ResponseStatusException`

## The handler's own code against the code around it

A blocker is cross-cutting when every use of it is in code Spring applies to the operation (a filter, the security configuration, an advice, a bean method whose product the framework consumes) and none is in the handler's own call tree.

| Operation | Blockers | In the handler's call tree | Cross-cutting only |
|---|---|---|---|
| `POST /settings/users` | 95 | 12 | 83 |
| `POST /settings/users/{userId}/delete` | 93 | 10 | 83 |
| `GET /api/v1/visits` | 94 | 5 | 89 |

In the write's own call tree:

- `tools.jackson.databind.ObjectMapper` in `ProcessedVisitJdbcService`
- `tools.jackson.core.type.TypeReference` in `NotificationJdbcService`
- `org.springframework.web.servlet.LocaleResolver` in `UserSettingsController`
- `org.springframework.context.MessageSource` in `I18nService`
- `org.springframework.web.multipart.MultipartFile` in `UserSettingsController`
- `org.springframework.ui.Model` in `UserSettingsController`
- `org.springframework.util.StringUtils` in `UserSettingsController`
- `org.springframework.cache.annotation.Cacheable` in `UserJdbcService`
- `org.springframework.context.i18n.LocaleContextHolder` in `I18nService`
- `org.springframework.core.io.ClassPathResource` in `UserSettingsController`
- `org.springframework.cache.annotation.CacheEvict` in `UserSettingsJdbcService`
- `tools.jackson.core.JacksonException` in `ProcessedVisitJdbcService$1`

Where the write's cross-cutting blockers are first met, by application class:

`SecurityConfig` 14, `CustomOidcUserService` 10, `AppConfig` 7, `SetupFilter` 6, `OidcSecurityConfiguration` 6, `WebConfig` 4, `ClearCacheOnStartupListener` 4, `UserSseEmitterService` 4, `QuartzConfig` 3, `RedisSocketConnectionConfiguration` 3, `MapLibreMapStylesService` 3, `NotificationService` 2, `CustomErrorController` 2, `FlywayCustomizer` 2, `MagicLinkAuthenticationFilter` 2, `CsrfCookieFilter` 2, `QuartzConfig$AutowiringSpringBeanJobFactory` 2, `ReittiIntegrationService` 2, `CustomAuthenticationSuccessHandler` 1, `MapStyleControllerAdvice` 1, `NotificationConfig` 1, `SsoSafeTokenBasedRememberMeServices` 1, `VersionService` 1.

Some of these classes act on every request (`SecurityConfig`,
`SetupFilter`, `CsrfCookieFilter`, `MagicLinkAuthenticationFilter`,
`WebConfig`, `MapStyleControllerAdvice`, the remember-me services).
Others act at startup or in the background (`FlywayCustomizer`,
`QuartzConfig`, `ClearCacheOnStartupListener`,
`RedisSocketConnectionConfiguration`); the closure counts them because
the framework, not the application, consumes what they produce, and
the analysis does not yet tell a request-time consumer from a
startup-time one. That makes the count an upper bound.

Across the service's 295 operations, 3 have no blocker in their own call tree; all 295 have at least 45 once the cross-cutting code is counted.
