# The pilot's wiring and region: what can be measured today

Measured on 10 December 2026 by the orchestrator, on reitti's jar as
the census built it (SHA-256 `b8b2bbc8…a24c8f`), after `rt/config`
learned to read `spring.config.import` (commit 90974ccd, not yet
reviewed). The service was booted under `jago witness` with JDK 25
against PostGIS 17-3.5 and Redis 7 in containers; the reference
configuration is the clerk's `default` with the datasource and Redis
moved onto the containers.

## The build now reaches its questions

`jago build` gets through the region stage (stage 2), which it could
not before, and stops, as it should, with 296 open decision
points and no Go written. All 295 operations are on Java.
Removing the beans that the reference configuration does not register
lowers the blockers of the three pilot operations:

| Operation | Blockers before the region stage | After |
|---|---|---|
| `POST /settings/users` | 95 | 73 |
| `POST /settings/users/{userId}/delete` | 93 | 71 |
| `GET /api/v1/visits` | 94 | 72 |

The smallest closure in the service now has 37 blockers.

## Bean candidates against what Spring registered

`jago candidates <jar> <facts>` evaluates every statically known bean
candidate with its guards under the reference configuration and
compares the result with the witness's bean list.

| | Count |
|---|---|
| Bean candidates jago derives from the jar | 896 |
| Beans Spring registered | 749 |
| Registered by both | 659 |
| Registered by jago and not by Spring | 0 |
| Registered by Spring, denied by a jago guard | 13 |
| Registered by Spring with no static candidate | 77 |
| Import selectors and registrars met (not followed) | 88 |
| Condition classes with no Go implementation, answered by the witness | {'org.springframework.boot.actuate.autoconfigure.endpoint.condition.OnAvailableEndpointCondition': 24, 'org.springframework.boot.actuate.autoconfigure.info.OnEnabledInfoContributorCondition': 8, 'org.springframework.boot.actuate.autoconfigure.web.server.OnManagementPortCondition': 3, 'org.springframework.boot.autoconfigure.condition.OnBeanCondition': 4, 'org.springframework.boot.autoconfigure.context.MessageSourceAutoConfiguration$ResourceBundleCondition': 1, 'org.springframework.boot.autoconfigure.info.ProjectInfoAutoConfiguration$GitResourceAvailableCondition': 1, 'org.springframework.boot.autoconfigure.task.TaskExecutorConfigurations$OnExecutorCondition': 1, 'org.springframework.boot.autoconfigure.web.OnEnabledResourceChainCondition': 2, 'org.springframework.boot.flyway.autoconfigure.FlywayAutoConfiguration$FlywayDataSourceCondition': 1, 'org.springframework.boot.health.autoconfigure.contributor.OnEnabledHealthIndicatorCondition': 6, 'org.springframework.boot.http.converter.autoconfigure.HttpMessageConvertersAutoConfiguration$NotReactiveWebApplicationCondition': 1, 'org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration$EmbeddedDatabaseCondition': 1, 'org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration$PooledDataSourceCondition': 1, 'org.springframework.boot.micrometer.metrics.autoconfigure.CompositeMeterRegistryConfiguration$MultipleNonPrimaryMeterRegistriesCondition': 1, 'org.springframework.boot.micrometer.metrics.autoconfigure.export.OnMetricsExportEnabledCondition': 1, 'org.springframework.boot.micrometer.metrics.autoconfigure.logging.logback.LogbackMetricsAutoConfiguration$LogbackLoggingCondition': 1, 'org.springframework.boot.quartz.autoconfigure.QuartzAutoConfiguration$JdbcStoreTypeConfiguration$QuartzDataSourceInitializationConfiguration$OnQuartzDatasourceInitializationCondition': 1, 'org.springframework.boot.security.autoconfigure.MissingAlternativeUserDetailsManagerOrUserPropertiesConfigured': 1, 'org.springframework.boot.security.autoconfigure.web.servlet.DefaultServletWebSecurityCondition': 2, 'org.springframework.boot.security.oauth2.client.autoconfigure.reactive.ReactiveOAuth2ClientAutoConfiguration$NonServletApplicationCondition': 1, 'org.springframework.boot.sql.autoconfigure.init.OnSqlInitializationCondition': 1, 'org.springframework.boot.webmvc.autoconfigure.DispatcherServletAutoConfiguration$DefaultDispatcherServletCondition': 1, 'org.springframework.boot.webmvc.autoconfigure.DispatcherServletAutoConfiguration$DispatcherServletRegistrationCondition': 1, 'org.springframework.boot.webmvc.autoconfigure.error.ErrorMvcAutoConfiguration$ErrorTemplateMissingCondition': 1} |
| The same, absent from Spring's condition report | {'com.dedicatedcode.reitti.config.OnPropertyNotEmptyCondition at com.dedicatedcode.reitti.config.RedisSocketConnectionConfiguration#redisConnectionFactory': 1, 'com.dedicatedcode.reitti.config.OnPropertyNotEmptyCondition at com.dedicatedcode.reitti.controller.PanoramaxPanelController': 1, 'com.dedicatedcode.reitti.config.OnPropertyNotEmptyCondition at com.dedicatedcode.reitti.controller.api.PanoramaxApiController': 1, 'com.dedicatedcode.reitti.config.OnPropertyNotEmptyCondition at com.dedicatedcode.reitti.service.PanoramaxService': 1, 'org.springframework.boot.actuate.autoconfigure.endpoint.condition.OnAvailableEndpointCondition at org.springframework.boot.actuate.autoconfigure.startup.StartupEndpointAutoConfiguration': 1, 'org.springframework.boot.security.autoconfigure.ReactiveUserDetailsServiceAutoConfiguration$RSocketEnabledOrReactiveWebApplication at org.springframework.boot.security.autoconfigure.ReactiveUserDetailsServiceAutoConfiguration': 1} |

No bean is registered by jago that Spring does not register.

## The thirteen beans a guard wrongly denies


- **10 beans of Boot's cache auto-configuration** (`cacheAutoConfigurationValidator`, `cacheManagerCustomizers`, `cacheMetricsRegistrar`, `org.springframework.boot.cache.autoconfigure.CacheAutoConfiguration`, `org.springframework.boot.cache.autoconfigure.metrics.CacheMeterBinderProvidersConfiguration`, `org.springframework.boot.cache.autoconfigure.metrics.CacheMeterBinderProvidersConfiguration$RedisCacheMeterBinderProviderConfiguration`, `org.springframework.boot.cache.autoconfigure.metrics.CacheMetricsAutoConfiguration`, `org.springframework.boot.cache.autoconfigure.metrics.CacheMetricsRegistrarConfiguration`, `redisCacheMeterBinderProvider`, `spring.cache-org.springframework.boot.cache.autoconfigure.CacheProperties`).
  `CacheAutoConfiguration` is conditional on a bean of type
  `CacheAspectSupport`. That bean comes from `@EnableCaching`, which
  imports its configuration through an import selector
  (`CachingConfigurationSelector`). jago records selectors and
  registrars as dynamic imports and does not follow them, so the bean
  is not in its universe and the condition evaluates to false. This is
  a defect in the candidate universe, not in the service: a condition
  on a bean that an unfollowed selector may register is not decidable
  from the static universe and must not be answered "no". Two of the
  three pilot operations use `@Cacheable` or `@CacheEvict`.
- **3 beans behind the application's own condition class**
  (`panoramaxApiController`, `panoramaxPanelController`, `panoramaxService`; `OnPropertyNotEmptyCondition`). Spring's
  condition report does not cover conditions on scanned components,
  so this command has no answer for it and denies. In `jago build` it
  is an open question (it is the first of the 296 listed).

## What this says about 🎯T8 on the pilot

T8's bean-equality criterion is about the wiring a build emits for
converted operations. No operation of reitti is converted, so there is
no emitted wiring to compare, and `jago wiringcheck` stops at the open
questions. What is measured above is the layer beneath it. On that
layer: no false registration, thirteen false denials (eight from one
unfollowed import selector, five from a condition the witness cannot
answer here), and 77 of Spring's beans that have no static candidate
at all (registered programmatically or through selectors and
registrars). T8 cannot be marked achieved on the pilot from this.

