# Lifecycle registration check of 907c4088

Independent check of the witness and sweep added in `907c4088` (branch tip `907c40880320cdfc7b3d7d1f737701dd7d80fdbd`). The maker was Astra. This pass did not re-run cv 4151 or cv 4152, and it does not judge 🎯T4.

JDK 21.0.13.1. The context was `AnnotationConfigApplicationContext` on the census Spring jars, not a corpus boot. cv 4162 ran the four boots. Its non-zero exit is the out-of-module checker failing to compile; the boots had already written their results. cv 4165 compiled the sweep inside this module and exited 0. The temporary package was removed. No product source, reference input, or oracle file was changed.

The probe, compiled separately for `javax.annotation` and `jakarta.annotation`, asked Spring to call both phases: interface callbacks, private and inherited and interface-default annotations, a static `@PostConstruct`, a CGLIB `@Configuration`, a `FactoryBean`, `@Bean` init and destroy with both element orders, `destroyMethod=""`, inferred `close` and `shutdown`, an explicit `(inferred)`, and two programmatic init methods and two destroy methods where that API exists. Each called method logged its phase. The witness was the commit's `Lifecycle.java`, run at readiness, before close.

## What held

On Spring 6.2.19 and 7.0.10 the witness rows and the calls agree. The parent context called 17 init methods and 18 destroy methods. The witness recorded those 35 registrations and no others. Phases were not swapped. `last` and `initSealed` carry `destroyMethod` before `initMethod` in the class file; both inits were recorded, and `initSealed` did not record `close` or `shutdown`. `sealed`, whose only element is `destroyMethod=""`, was not called and was not a lifecycle participant. `dual` recorded `shutdown` only. Inferred beans recorded `close` or `shutdown`, not the token `(inferred)`.

`ifaceAfter` was one interface row, not a second definition row, and `afterPropertiesSet` ran once. The factory bean's callbacks were on `probe.Maker`, not the product. The configuration class was `probe.CaseConfig`, not the CGLIB name. Private, inherited, static, and interface-default methods were recorded on the instance class. `SmartLifecycle` start and stop ran and were not filed as init or destroy.

The sweep matched all 31 registrations that a static rule can see. A higher-ranked kind did not hide the lifecycle role: `Annotated` and `Both` are `container-access` first, `ListenerBean` is too, `Maker` is `definition-phase` first, and `CaseConfig` is `definition-phase` first. Each matched. `InitSealed` remained a lifecycle participant through `@Bean`.

On 6.2.19 and 7.0.10, with an empty problem list, `unconfirmed_hosts` was `probe/ChildOnly`, `probe/LazyBean`, `probe/ProtoBean`, `probe/ParentAnno`, and `probe/Hook`. The child bean, the untouched lazy singleton, and the untouched prototype were not in the root snapshot. `ParentAnno` and `Hook` declare the annotations; the instances `ChildOfParent` and `WithIface` matched.

## Objection

Spring 5.1.7 and 5.3.39 do not have `DisposableBeanAdapter.destroyMethodNames`. Both have `destroyMethodName` as one `String`. 5.1.7 also has no `invokeAutoCloseable`. The witness reads `invokeAutoCloseable` and then casts `destroyMethodNames` to `String[]` inside one try around the whole map. The first adapter throws, and nothing already queued is kept.

In both live contexts that dropped every interface and custom destroy. Twelve called methods were absent from the witness: `both.destroy`, `maker.destroy`, `disposablePlus.destroy`, `disposablePlus.stop`, `first.stop`, `last.stop`, `packInit.packStop`, `dual.shutdown`, `shutdownOnly.shutdown`, `inferred.close`, `explicitInferred.close`, and `multi.omega`. The adapter map had those values. On 5.3.39, `inferred` had `invokeAutoCloseable=true` and `disposablePlus` had `destroyMethodName=stop`. On 5.1.7, inferred close was the string `destroyMethodName=close`. Annotation destroys and the init rows were still recorded. 5.1.7 has one init-method slot, so `beta` and `later` were not installed; that is the old API, not a dropped registration.

The problem string names the missing field, so the failure is not silent. It is coarser than the field. `compareLifecycle` then omits `unconfirmed_hosts` whenever the record has a problem. The five beans that were only destroys (`Inferred`, `ExplicitInferred`, `ShutdownOnly`, `Dual`, `DisposablePlus`) appear in neither `observed` nor `unconfirmed_hosts`. litemall's 5.1.7 jars and eladmin's 5.3.39 jars have this layout. This pass did not boot those applications.

## Limits

The callback array is sorted by each row's JSON text. On 6.2.19, `multi` ran `omega` and then `later`; the witness lists `later` first. Both rows are phase `destroy`. The record is not call order.

`unconfirmed_hosts` is one bit per class. One matched row removes the host. This probe did not leave a created singleton with one recorded phase and one missing phase on a clean record.

`Multi` was registered with `RootBeanDefinition`, with no `@Bean` and no lifecycle type. Its four 6.2.19 rows are `missing-participant`. That is the static sweep saying it cannot see the definition, after the witness recorded the calls.

A complete record still cannot see a child context, a singleton that has not been created, or a prototype that has not been created. Those hosts are unconfirmed rather than matched. `SmartLifecycle` is outside this comparison.
