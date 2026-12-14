# PetClinic REST participant assertions after J53

**Verdict.** Keep the build provisional. I reject the claim that the
EntityManagerFactory can be ignored on the basis of the JDBC handler
closures. I cannot accept the other 15 on these reports. There is no
passing operation replay for the build. No change to the decisions
or the oracle follows from this check.

Claude Opus 5.5 (generator maker) proposed the assertions. Codex Astra
checked them on 15 December against the existing JVM witness and the
clerk's replay records. This is a review of those records. The new
wiring test was written by this checker and supplies none of this verdict.

## Evidence reviewed

I counted the entries beginning with `id: participant:` in
[the proposed decisions](../../pilots/petclinic-rest/decisions.yaml).
There are 16, despite the introductory comment saying two. I looked
up each name after the factory separator in the
[reference bean map](../../pilots/petclinic-rest/facts/reference.json).
All 15 bean names are present for profiles postgres and jdbc. The
remaining assertion concerns an import selector, which need not be a
bean. Presence proves registration, not whether omitting a participant
preserves behaviour.

The [second replay](../../pilots/petclinic-rest/reports/replay-2026-12-11b.json)
(cv 2085) passed four and failed 13. Both the
[fifth](../../pilots/petclinic-rest/reports/replay-2026-12-11e.json)
(cv 2161) and [sixth](../../pilots/petclinic-rest/reports/replay-2026-12-11f.json)
(cv 2174, cac76648) passed zero and failed 17, with zero errors. In the
sixth, grouping the first element of each case's differences by channel,
step and value gives 14 startup read counts of two versus one, the
additional startup read in owners-denied, and an unexpected
`select current_catalog` at the first create step in owner-create and
visit-rollback. Across all difference entries I counted 17 SQL and
three transaction entries. There were no HTTP entries. The oracle
maker owns the classification of that read (🎯T17). These are old
runs and cannot attest to a different binary.

## Findings by assertion

| Participants | Finding |
|---|---|
| HibernateJpaConfiguration#entityManagerFactory (1) | The witness reports both an entity manager factory and a JpaTransactionManager from HibernateJpaConfiguration alongside the JDBC repositories. Startup can affect the pooled connection before a handler runs. The second replay and the changed timing in the subsequent runs contradict the assumption that reachability from the handler alone settles the issue. |
| jdbcConnectionDetailsHikariBeanPostProcessor (1) | The boot uses PropertiesJdbcConnectionDetails. This supports the stated source of the settings. It says nothing about equality of pool initialisation. |
| JpaRepositoriesImportSelector and metricsRepositoryMethodInvocationListenerBeanPostProcessor (2) | There are seven application Jdbc…RepositoryImpl beans. No evidence of a Spring Data repository on these paths was found in the reference. This does not cover another profile or exclude registrar side effects. |
| persistenceExceptionTranslationPostProcessor, methodValidationPostProcessor, internalAutoProxyCreator, projectingArgumentResolverBeanPostProcessor and authorizationProxyFactory (5) | The invalid owner and visit, denied owners, rollback and lost acknowledgement cases have no reported HTTP differences on the sixth replay. That result is bounded to those requests. It does not establish equivalence of every method constraint, advisor, exception translation or projection. |
| springDocApiVersionCustomizer, SameManagementContextConfiguration, healthEndpointGroupMembershipValidator and healthEndpointGroupsBeanPostProcessor (4) | These are registered. The frozen cases exercise the owners and visits operations. None isolates the effect of these four on startup. |
| meterRegistryPostProcessor, observationRegistryPostProcessor and webMvcObservationFilter (3) | The HTTP observations do not refute these three. No paired observation with just one omitted isolates its effect. |

A clean replay through the original oracle and a review of the exact
candidate remain necessary before removing the provisional restriction.
No new exemption or change to a comparison threshold is justified.
