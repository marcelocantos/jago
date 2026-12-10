# Experiment: the JPA transaction manager replaced

Not the reference build. [decisions.yaml](decisions.yaml) is the
reference decisions without the keep-on-java decisions of the three
operations and with one `replacement` decision: Go builds
`HibernateJpaConfiguration#transactionManager` as rt/jdbc's data-source
transaction manager. The claim is that, for operations that use only
JDBC inside their transactions, the JPA transaction manager is
observably the same. It is risky and honoured only by
`jago build -provisional`; its proper home is a pack bean recorded
against real Spring with JPA on the class path.

Result: the three operations planned, wired, translated and compiled,
and the binary then refused to start on the application's
`ObjectMapper` (rt/json has no record of Jackson 3.1.8's settings; the
list is in the parent README). The build now stops at stage 5 with that
reason, so no oracle run of converted code was possible.
