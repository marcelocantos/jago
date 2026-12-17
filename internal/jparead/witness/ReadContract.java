// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.AnnotatedElement;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.*;
import jakarta.persistence.*;
import org.hibernate.engine.spi.SessionFactoryImplementor;
import org.hibernate.event.spi.EventType;
import org.hibernate.jpa.event.spi.CallbackType;
import org.hibernate.metamodel.mapping.BasicValuedModelPart;
import org.springframework.aop.framework.Advised;
import org.springframework.asm.*;
import org.springframework.boot.context.properties.source.*;
import org.springframework.cache.interceptor.CacheInterceptor;
import org.springframework.context.ApplicationContext;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.data.jpa.repository.*;
import org.springframework.orm.jpa.JpaTransactionManager;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.interceptor.TransactionInterceptor;
import org.springframework.web.bind.annotation.*;

// A closed vocabulary for the parts of an application model that a read
// plan replaces. A new framework feature needs a model and a recording
// before it can be admitted. An unrecognised name is the route's blocker.
final class ReadContract {
    static void check(boolean ok, String why) { ReadWitness.require(ok, why); }

    static void annotations(AnnotatedElement element, Class<?>... allowed) {
        var known=List.of(allowed);
        for (var a:element.getDeclaredAnnotations()) {
            check(known.contains(a.annotationType()), "unsupported @"+a.annotationType().getName()+" on "+element);
        }
    }

    // Jackson resolves annotations from interfaces and superclasses as
    // well as the concrete type. Include Object even for interface roots.
    static void hierarchy(Class<?> type,java.util.function.Consumer<Class<?>> inspect) {
        var seen=new HashSet<Class<?>>();
        var queue=new ArrayDeque<Class<?>>();
        queue.add(type);
        queue.add(Object.class);
        while (!queue.isEmpty()) {
            var c=queue.remove();
            if (!seen.add(c)) continue;
            inspect.accept(c);
            if (c.getSuperclass()!=null) queue.add(c.getSuperclass());
            Collections.addAll(queue,c.getInterfaces());
        }
    }

    // Walk the same callbacks MVC discovers, including inherited and
    // interface default methods. A view may already have proved the exact
    // binder and model factory it consumed. No class-wide exemption.
    static void controller(ApplicationContext ctx,Class<?> controller,Set<String> accounted) throws Exception {
        var binders=org.springframework.core.MethodIntrospector.selectMethods(controller,
            org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.INIT_BINDER_METHODS);
        var models=org.springframework.core.MethodIntrospector.selectMethods(controller,
            org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.MODEL_ATTRIBUTE_METHODS);
        for (var method:binders) check(accounted.contains(ReadWitness.owner(method.getDeclaringClass())+"#"+ReadWitness.key(method)),
            "unsupported @InitBinder "+method);
        for (var method:models) check(accounted.contains(ReadWitness.owner(method.getDeclaringClass())+"#"+ReadWitness.key(method)),
            "unsupported @ModelAttribute "+method);
        var resolver=new org.springframework.web.method.annotation.ExceptionHandlerMethodResolver(controller);
        if (resolver.hasExceptionMappings()) {
            var handlers=org.springframework.core.MethodIntrospector.selectMethods(controller,
                (org.springframework.util.ReflectionUtils.MethodFilter)m->
                    org.springframework.core.annotation.AnnotationUtils.findAnnotation(m,ExceptionHandler.class)!=null);
            check(!handlers.isEmpty(),"unresolved @ExceptionHandler");
            for (var m:handlers) {
                var handler=AnnotatedElementUtils.findMergedAnnotation(m,ExceptionHandler.class);
                var status=AnnotatedElementUtils.findMergedAnnotation(m,ResponseStatus.class);
                annotations(m,ExceptionHandler.class,ResponseStatus.class);
                check(handler!=null && handler.value().length==1 && handler.produces().length==0 && status!=null &&
                    status.reason().isEmpty() && status.code().is4xxClientError() && controller.isAnnotationPresent(RestController.class)
                    && m.getDeclaringClass()==controller && Modifier.isPublic(m.getModifiers()) && !Modifier.isStatic(m.getModifiers())
                    && m.equals(resolver.resolveMethodByExceptionType(handler.value()[0])),"unsupported @ExceptionHandler "+m);
                if (handler.value()[0]==org.hibernate.LazyInitializationException.class) ReadWitness.failure(controller);
                else check(handler.value()[0]==NoSuchElementException.class && m.getParameterCount()==0
                    && m.getReturnType()==void.class && new ReadWitness.Body(m).is(Opcodes.RETURN),"unsupported @ExceptionHandler "+m);
            }
        }
        check(ctx.getBeansWithAnnotation(ControllerAdvice.class).isEmpty(),"unmodelled @ControllerAdvice");
    }

    // Configuration is default-deny, as in the web pack's property table,
    // and names are Boot's own: ConfigurationPropertySource.from is the view
    // the binder reads, so an environment variable is matched to a property
    // the way the binder matches it (SPRING_WEB_LOCALE_RESOLVER binds
    // spring.web.locale-resolver), not by a spelling rule of ours. Every
    // key the application supplies (files, profile files, the command line,
    // SPRING_APPLICATION_JSON, any other enumerable source) must be one the
    // read lane honours or has shown cannot change a converted answer, at
    // the value it needs. A key outside every namespace Boot's metadata
    // declares is accepted only when no application class can read
    // properties itself (@Value, Environment, Binder, ...). In the process
    // environment and system properties, which also carry unrelated
    // variables, every key in a Boot namespace must bind an allowed
    // property; the rest are not read. Hibernate's merged settings
    // (classpath hibernate.properties, system properties and
    // spring.jpa.properties) are checked the same way. Diagnostics name
    // keys as written, never values.
    static String configuration(ApplicationContext ctx, SessionFactoryImplementor factory) throws Exception {
        var env=(org.springframework.core.env.ConfigurableEnvironment)ctx.getEnvironment();
        var exact=new LinkedHashSet<ConfigurationPropertyName>();
        var maps=new LinkedHashSet<ConfigurationPropertyName>();
        var namespaces=new HashSet<String>();
        var resources=ctx.getClassLoader().getResources("META-INF/spring-configuration-metadata.json");
        while (resources.hasMoreElements()) {
            try (var in=resources.nextElement().openStream()) {
                for (var p:JsonProperties.metadata(in)) {
                    var name=ConfigurationPropertyName.ofIfValid(String.valueOf(p.get("name")));
                    if (name==null || name.getNumberOfElements()==0) continue;
                    exact.add(name);
                    namespaces.add(name.getElement(0,ConfigurationPropertyName.Form.UNIFORM));
                    if (String.valueOf(p.get("type")).startsWith("java.util.Map<")) maps.add(name);
                }
            }
        }
        check(exact.contains(ConfigurationPropertyName.of("spring.datasource.url")) && exact.contains(ConfigurationPropertyName.of("server.port")),
            "no Boot configuration metadata");
        boolean reads=readsProperties();
        var unsupported=new TreeSet<String>();
        for (var source:env.getPropertySources()) {
            String kind=source.getClass().getName();
            if (source instanceof org.springframework.core.env.PropertySource.StubPropertySource
                || source instanceof org.springframework.boot.env.RandomValuePropertySource
                || kind.equals("org.springframework.boot.context.properties.source.ConfigurationPropertySourcesPropertySource")) continue;
            if (!(source instanceof org.springframework.core.env.EnumerablePropertySource<?> enumerable)) {
                unsupported.add("property source "+source.getName());
                continue;
            }
            boolean system=source instanceof org.springframework.core.env.SystemEnvironmentPropertySource;
            boolean jvm=source.getName().equals(org.springframework.core.env.StandardEnvironment.SYSTEM_PROPERTIES_PROPERTY_SOURCE_NAME);
            if (system) {
                // The binder's own view of the environment: for each name it
                // could ask for, which variable answers. A variable in a Boot
                // namespace that answers no allowed name is refused.
                var view=(IterableConfigurationPropertySource)ConfigurationPropertySource.from(source);
                var claims=new HashMap<String,List<ConfigurationPropertyName>>();
                var asked=new LinkedHashSet<>(exact);
                view.stream().forEach(asked::add);
                for (var name:asked) {
                    var property=view.getConfigurationProperty(name);
                    if (property==null) continue;
                    String key=originKey(property);
                    if (key!=null) claims.computeIfAbsent(key,k->new ArrayList<>()).add(name);
                }
                for (var key:enumerable.getPropertyNames()) {
                    String first=key.contains("_")?key.substring(0,key.indexOf('_')):key;
                    if (!namespaces.contains(first.toLowerCase(Locale.ROOT).replace("-",""))) continue;
                    var names=claims.getOrDefault(key,List.of());
                    boolean ok=!names.isEmpty();
                    for (var name:names) {
                        var rule=rule(name,maps);
                        if (rule==null || name.toString().startsWith("spring.jpa.properties.") || !rule.test(String.valueOf(enumerable.getProperty(key)))) ok=false;
                    }
                    if (!ok) unsupported.add(key);
                }
                continue;
            }
            for (var key:enumerable.getPropertyNames()) {
                var name=ConfigurationPropertyName.adapt(key,'.');
                String first=name.getNumberOfElements()==0?"":name.getElement(0,ConfigurationPropertyName.Form.UNIFORM);
                boolean ok;
                if (!jvm && name.toString().startsWith("spring.jpa.properties.")) {
                    // An entry is a Hibernate setting under its own name.
                    var rule=HIBERNATE.get(key.substring(key.indexOf('.',key.indexOf("properties"))+1));
                    ok=rule!=null && rule.test(env.getProperty(key));
                } else if (!namespaces.contains(first)) {
                    // Outside Boot: read only through placeholders in other
                    // keys (judged by their resolved values), unless the
                    // application reads properties itself.
                    ok=jvm || !reads;
                } else {
                    var rule=rule(name,maps);
                    ok=rule!=null && rule.test(env.getProperty(key));
                }
                if (!ok) unsupported.add(key);
            }
        }
        var settings=factory.getServiceRegistry().requireService(org.hibernate.engine.config.spi.ConfigurationService.class).getSettings();
        for (var entry:settings.entrySet()) {
            String name=String.valueOf(entry.getKey());
            if (!(name.startsWith("hibernate.") || name.startsWith("jakarta.persistence.") || name.startsWith("javax.persistence."))) continue;
            var rule=HIBERNATE.get(name);
            if (rule==null || !rule.test(entry.getValue())) unsupported.add(name);
        }
        return unsupported.isEmpty()?"":"unsupported configuration: "+String.join(", ",unsupported);
    }

    // The allowed rule for a bound name: exact, an entry of a map-valued
    // property, or under an allowed prefix ("spring.jackson.").
    static java.util.function.Predicate<String> rule(ConfigurationPropertyName name,Set<ConfigurationPropertyName> maps) {
        for (var entry:PROPERTIES.entrySet()) {
            String key=entry.getKey();
            if (key.endsWith(".")) {
                if (ConfigurationPropertyName.of(key.substring(0,key.length()-1)).isAncestorOf(name)) return entry.getValue();
            } else {
                var allowed=ConfigurationPropertyName.of(key);
                if (allowed.equals(name) || (maps.contains(allowed) && allowed.isAncestorOf(name))) return entry.getValue();
            }
        }
        return null;
    }

    // The environment variable a bound property came from.
    static String originKey(ConfigurationProperty property) throws Exception {
        var origin=property.getOrigin();
        if (origin instanceof org.springframework.boot.origin.PropertySourceOrigin p) return p.getPropertyName();
        if (origin!=null) for (String getter:List.of("getProperty","getPropertyName")) {
            try { return String.valueOf(origin.getClass().getMethod(getter).invoke(origin)); }
            catch (NoSuchMethodException e) { /* next */ }
        }
        throw new UnsupportedOperationException("unknown property origin "+(origin==null?"null":origin.getClass().getName()));
    }

    // Whether any application class can read configuration itself.
    static boolean readsProperties() throws Exception {
        var markers=List.of("org/springframework/beans/factory/annotation/Value","org/springframework/core/env/Environment",
            "org/springframework/core/env/PropertyResolver","org/springframework/boot/context/properties/ConfigurationProperties",
            "org/springframework/boot/context/properties/bind/Binder","org/springframework/context/EnvironmentAware",
            "org/springframework/core/env/PropertySource");
        try (var jar=new java.util.jar.JarFile(System.getProperty("app.jar"))) {
            for (var e:Collections.list(jar.entries())) {
                if (!e.getName().startsWith("BOOT-INF/classes/") || !e.getName().endsWith(".class")) continue;
                String text=new String(jar.getInputStream(e).readAllBytes(),java.nio.charset.StandardCharsets.ISO_8859_1);
                for (String m:markers) if (text.contains(m)) return true;
            }
        }
        return false;
    }

    static java.util.function.Predicate<String> is(String value) { return value::equals; }
    static final java.util.function.Predicate<String> ANY=v->true;

    // Each entry is honoured by the generated code or shown not to change a
    // converted answer, for the reason given.
    static final Map<String,java.util.function.Predicate<String>> PROPERTIES=Map.ofEntries(
        // The generated binary connects with its own environment's settings.
        Map.entry("spring.datasource.url",ANY),Map.entry("spring.datasource.username",ANY),Map.entry("spring.datasource.password",ANY),
        Map.entry("spring.jpa.openinview",is("false")),
        Map.entry("spring.jpa.hibernate.ddlauto",is("none")),
        Map.entry("spring.jpa.hibernate.naming.physicalstrategy",is("org.hibernate.boot.model.naming.PhysicalNamingStrategySnakeCaseImpl")),
        Map.entry("server.port",is("0")),Map.entry("server.address",is("127.0.0.1")),
        Map.entry("server.servlet.contextpath",is("")),Map.entry("spring.mvc.servlet.path",is("/")),
        // The profile is recorded and matched against the generated binary's.
        Map.entry("spring.profiles.active",ANY),
        // Boot's own applicationInfo source: the process id and the jar's
        // version, which Boot writes only into log lines.
        Map.entry("spring.application.pid",ANY),Map.entry("spring.application.version",ANY),
        // Start-up work outside any request: off, so nothing it would do differs.
        Map.entry("spring.sql.init.mode",is("never")),Map.entry("spring.sql.init.schemalocations",ANY),Map.entry("spring.sql.init.datalocations",ANY),
        Map.entry("spring.docker.compose.enabled",is("false")),
        // Views and messages are measured by rendering through the app's own
        // engine and MessageSource, so their sources are in the recording.
        Map.entry("spring.thymeleaf.mode",is("HTML")),Map.entry("spring.messages.basename",ANY),
        // The witness reads each cache's built Caffeine policy and refuses
        // options it does not model, so the cache type and spec are measured.
        Map.entry("spring.cache.caffeine.spec",ANY),Map.entry("spring.cache.type",ANY),
        // Every mapper, generator and serialization feature of the app's own
        // mapper is checked against the defaults, and properties are found
        // through its own introspection, so spring.jackson.* is measured.
        Map.entry("spring.jackson.",ANY),
        // Logs only.
        Map.entry("logging.level",ANY),
        // Actuator endpoints answer under the default /actuator base path and
        // static resources from the lowest-precedence mapping; neither is a
        // converted route, and neither changes one's answer.
        Map.entry("management.endpoints.web.exposure.include",ANY),
        Map.entry("spring.web.resources.cache.cachecontrol.maxage",ANY));

    static final java.util.function.Predicate<Object> SET=v->true;

    // Hibernate settings Spring's JPA bootstrap supplies. Anything else, from
    // spring.jpa.properties, system properties or a classpath
    // hibernate.properties, is refused until modelled.
    static final Map<String,java.util.function.Predicate<Object>> HIBERNATE=Map.ofEntries(
        // Batch sizes, table and column names are read from the built
        // metamodel, so these are measured rather than assumed.
        Map.entry("hibernate.default_batch_fetch_size",SET),
        Map.entry("hibernate.implicit_naming_strategy",SET),Map.entry("hibernate.physical_naming_strategy",SET),
        // Which classes are entities is read from the metamodel too.
        Map.entry("hibernate.archive.scanner",SET),Map.entry("hibernate.persistenceUnitName",SET),
        // Bootstrap handles: a cfg.xml's settings are merged into these.
        Map.entry("hibernate.boot.CfgXmlAccessService.key",SET),
        // Bean containers serve listeners and converters, which are refused by name.
        Map.entry("hibernate.resource.beans.container",SET),Map.entry("hibernate.cdi.extensions",SET),
        // The connection source; the generated binary has its own.
        Map.entry("hibernate.connection.datasource",SET),
        Map.entry("jakarta.persistence.nonJtaDataSource",SET),Map.entry("javax.persistence.nonJtaDataSource",SET),
        // Connection and transaction handling are held at Spring's values, which
        // the recorded transaction boundaries reflect.
        Map.entry("hibernate.connection.handling_mode",v->String.valueOf(v).equals("DELAYED_ACQUISITION_AND_HOLD")),
        Map.entry("hibernate.transaction.coordinator_class",v->String.valueOf(v).equals("jdbc")
            || v==org.hibernate.resource.transaction.backend.jdbc.internal.JdbcResourceLocalTransactionCoordinatorBuilderImpl.class),
        // Boot's choice when there is no JTA transaction manager: resource-local
        // transactions only.
        Map.entry("hibernate.transaction.jta.platform",v->"org.hibernate.engine.transaction.jta.platform.internal.NoJtaPlatform"
            .equals(v instanceof String name?name:v.getClass().getName())),
        // No region factory setting is admitted, so there is no second-level
        // cache for the mode to select.
        Map.entry("jakarta.persistence.sharedCache.mode",SET),
        // Bean Validation runs on persist, update and remove, never on a read.
        // Writes (T29.4) must model it before they convert.
        Map.entry("jakarta.persistence.validation.mode",SET));
    // Both Jackson generations expose size and membership on the
    // merged class annotations. Jackson 2's compact representations
    // cannot enumerate them. Require every entry to be accounted for.
    static void jsonAnnotations(Class<?> type,int count,
            java.util.function.Predicate<Class<? extends java.lang.annotation.Annotation>> present) {
        var known=Set.of(FunctionalInterface.class,Entity.class,Table.class,MappedSuperclass.class,jakarta.xml.bind.annotation.XmlRootElement.class);
        hierarchy(type,c->{
            for (var a:c.getDeclaredAnnotations()) {
                var annotation=a.annotationType();
                check(!present.test(annotation) || known.contains(annotation),"unsupported merged @"+annotation.getName());
            }
        });
        check(known.stream().filter(present).count()==count,"unknown merged Jackson annotations on "+type.getName());
    }

    static void session(ApplicationContext ctx, SessionFactoryImplementor factory) {
        var env=ctx.getEnvironment();
        check(env.getProperty("server.servlet.context-path","").isEmpty()
            && env.getProperty("spring.mvc.servlet.path","/").equals("/"),"unsupported servlet mapping");
        var managers=ctx.getBeansOfType(PlatformTransactionManager.class);
        check(ctx.getBeanNamesForType(EntityManagerFactory.class).length==1 && managers.size()==1,
            "need one entity manager factory and transaction manager");
        var tm=managers.values().iterator().next();
        check(tm.getClass()==JpaTransactionManager.class
            && ((JpaTransactionManager)tm).getEntityManagerFactory().unwrap(SessionFactoryImplementor.class)==factory,
            "unrecognised JPA transaction manager");
        var options=factory.getSessionFactoryOptions();
        check(!options.isQueryCacheEnabled() && options.getInterceptor().getClass().getName().equals("org.hibernate.internal.EmptyInterceptor"),
            "query cache or custom Hibernate interceptor");
        var registry=factory.getEventEngine().getListenerRegistry();
        var events=Map.of(EventType.LOAD,"DefaultLoadEventListener",EventType.PRE_LOAD,"DefaultPreLoadEventListener",
            EventType.POST_LOAD,"DefaultPostLoadEventListener",EventType.INIT_COLLECTION,"DefaultInitializeCollectionEventListener");
        for (var event:events.entrySet()) {
            var listeners=registry.getEventListenerGroup(event.getKey());
            check(listeners.count()==1, "unsupported listeners for "+event.getKey());
            for (var listener:listeners.listeners())
                check(listener.getClass().getName().equals("org.hibernate.event.internal."+event.getValue()),
                    "unsupported Hibernate listener "+listener.getClass().getName());
        }
    }

    // Reflection omits annotations with CLASS retention. With no runtime
    // semantics available to inspect, reject those declarations too.
    static void invisible(Class<?> c) throws java.io.IOException {
        try (var in=c.getResourceAsStream("/"+ReadWitness.owner(c)+".class")) {
            new ClassReader(in).accept(new ClassVisitor(Opcodes.ASM9) {
                public AnnotationVisitor visitAnnotation(String desc,boolean visible) {
                    check(visible,"unrecognised annotation "+desc+" on "+c.getName());
                    return null;
                }
                public FieldVisitor visitField(int access,String name,String desc,String sig,Object value) {
                    return new FieldVisitor(Opcodes.ASM9) {
                        public AnnotationVisitor visitAnnotation(String type,boolean visible) {
                            check(visible,"unrecognised annotation "+type+" on "+c.getName()+"."+name);
                            return null;
                        }
                    };
                }
                public MethodVisitor visitMethod(int access,String name,String desc,String sig,String[] exceptions) {
                    return new MethodVisitor(Opcodes.ASM9) {
                        public AnnotationVisitor visitAnnotation(String type,boolean visible) {
                            check(visible,"unrecognised annotation "+type+" on "+c.getName()+"."+name);
                            return null;
                        }
                    };
                }
            },ClassReader.SKIP_CODE);
        }
    }

    static void entity(Class<?> type, SessionFactoryImplementor factory) throws java.io.IOException {
        for (var c=type; c!=Object.class; c=c.getSuperclass()) {
            invisible(c);
            annotations(c,Entity.class,Table.class,MappedSuperclass.class);
            for (var f:c.getDeclaredFields()) {
                annotations(f,Id.class,Column.class,ManyToMany.class,JoinTable.class,GeneratedValue.class,org.hibernate.annotations.BatchSize.class,
                    com.fasterxml.jackson.annotation.JsonIgnore.class,jakarta.validation.constraints.NotBlank.class,
                    jakarta.validation.constraints.Size.class);
            }
            for (var m:c.getDeclaredMethods()) annotations(m,com.fasterxml.jackson.annotation.JsonIgnore.class,
                jakarta.xml.bind.annotation.XmlElement.class);
            for (var ctor:c.getDeclaredConstructors()) annotations(ctor);
        }
        var callbacks=factory.getEventEngine().getCallbackRegistry();
        for (var kind:CallbackType.values())
            check(!callbacks.hasRegisteredCallbacks(type,kind),"unsupported callback "+kind+" on "+type.getName());
    }

    static void scalar(org.hibernate.metamodel.mapping.ModelPart attr,String name,Class<?> type) {
        check(attr instanceof BasicValuedModelPart,"unsupported attribute "+name);
        var scalar=(BasicValuedModelPart)attr;
        var jdbc=scalar.getJdbcMapping();
        check(jdbc.getValueConverter()==null,"unsupported converter on "+name);
        // Both provider lines report no custom expression for simple ids.
        String column=attr instanceof org.hibernate.metamodel.mapping.BasicEntityIdentifierMapping?null:
            org.hibernate.sql.Template.TEMPLATE+"."+scalar.getSelectionExpression();
        check(jdbc.getJavaTypeDescriptor().getJavaTypeClass()==type && Objects.equals(column,scalar.getCustomReadExpression())
            && !scalar.isFormula(),"unsupported read expression or type on "+name);
    }

    record Receiver(Object target, boolean transactional) {}

    static Receiver receiver(ApplicationContext ctx,Class<?> c,Method method,boolean service) throws Exception {
        var transaction=org.springframework.transaction.annotation.Transactional.class;
        if (service) {
            check(c.isAnnotationPresent(org.springframework.stereotype.Service.class),"expected a Spring service");
            annotations(c,org.springframework.stereotype.Service.class,transaction);
            annotations(method,transaction);
            for (var p:method.getParameters()) annotations(p);
        } else {
            annotations(c,RestController.class,org.springframework.stereotype.Controller.class,RequestMapping.class);
            annotations(method,GetMapping.class,ResponseBody.class,transaction);
            for (var p:method.getParameters()) annotations(p,RequestParam.class,PathVariable.class);
        }
        check(method.getDeclaringClass()==c && java.lang.reflect.Modifier.isPublic(method.getModifiers())
            && !java.lang.reflect.Modifier.isStatic(method.getModifiers()),"unsupported receiver method");
        Object bean=ctx.getBean(c);
        boolean active=false;
        var seen=Collections.newSetFromMap(new IdentityHashMap<Object,Boolean>());
        while (bean instanceof Advised proxy) {
            check(seen.add(bean) && proxy.getTargetSource().isStatic(),"dynamic or circular proxy");
            for (var advisor:proxy.getAdvisors()) {
                var advice=advisor.getAdvice();
                check(advice.getClass()==TransactionInterceptor.class && advisor.getClass()==
                    org.springframework.transaction.interceptor.BeanFactoryTransactionAttributeSourceAdvisor.class,
                    "unsupported receiver advisor "+advice.getClass().getName());
                var interceptor=(TransactionInterceptor)advice;
                var attr=interceptor.getTransactionAttributeSource().getTransactionAttribute(method,c);
                if (attr!=null) {
                    check(!active && !java.lang.reflect.Modifier.isFinal(method.getModifiers())
                        && org.springframework.aop.support.AopUtils.canApply(advisor,c)
                        && (interceptor.getTransactionManager()==null ||
                            interceptor.getTransactionManager()==ctx.getBean(PlatformTransactionManager.class)),
                        "unsupported transaction advisor");
                    ReadWitness.readOnly(attr);
                    active=true;
                }
            }
            bean=proxy.getTargetSource().getTarget();
        }
        check(bean!=null && bean.getClass()==c,"unexpected receiver target");
        check(active==(method.isAnnotationPresent(transaction)||c.isAnnotationPresent(transaction)),
            "inactive or implicit transaction advice");
        return new Receiver(bean,active);
    }

    static Class<?> dependency(ApplicationContext ctx,Receiver receiver,ReadWitness.Call ref) throws Exception {
        var c=receiver.target().getClass();
        var field=c.getDeclaredField(ref.name());
        field.setAccessible(true);
        check(ref.owner().equals(ReadWitness.owner(c)) && ref.descriptor().equals(Type.getDescriptor(field.getType()))
            && ctx.getBeanNamesForType(field.getType()).length==1 && field.get(receiver.target())==ctx.getBean(field.getType()),
            "unresolved dependency "+ref.name());
        return field.getType();
    }

    static void repository(Class<?> repo,Method m) {
        annotations(repo,org.springframework.stereotype.Repository.class);
        for (var parent:repo.getInterfaces()) {
            check(parent==JpaRepository.class || parent==org.springframework.data.repository.Repository.class,
                "unsupported repository parent "+parent.getName());
        }
        for (var annotation:List.of(org.springframework.data.jpa.repository.EntityGraph.class,Lock.class,QueryHints.class,Modifying.class)) {
            check(!AnnotatedElementUtils.hasAnnotation(m,annotation),"unsupported merged @"+annotation.getSimpleName());
        }
        annotations(m,org.springframework.transaction.annotation.Transactional.class,
            org.springframework.cache.annotation.Cacheable.class,org.springframework.data.jpa.repository.Query.class);
        for (var p:m.getParameters()) annotations(p,org.springframework.data.repository.query.Param.class);
    }

    static void advisor(Object advice) {
        var name=advice.getClass().getName();
        check(advice.getClass()==TransactionInterceptor.class || advice.getClass()==CacheInterceptor.class ||
            Set.of("org.springframework.dao.support.PersistenceExceptionTranslationInterceptor",
                "org.springframework.data.jpa.repository.support.CrudMethodMetadataPostProcessor$CrudMethodMetadataPopulatingMethodInterceptor",
                "org.springframework.data.projection.DefaultMethodInvokingMethodInterceptor",
                "org.springframework.data.repository.core.support.QueryExecutorMethodInterceptor",
                "org.springframework.data.repository.core.support.RepositoryFactorySupport$ImplementationMethodExecutionInterceptor").contains(name),
            "unsupported repository advisor "+name);
    }
}
