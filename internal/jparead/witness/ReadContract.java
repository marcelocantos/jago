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

    // Look at effective, enumerable property names, including relaxed
    // environment variables. Diagnostics contain names only, never values.
    static String configuration(ApplicationContext ctx) {
        var env=(org.springframework.core.env.ConfigurableEnvironment)ctx.getEnvironment();
        var unsupported=new TreeSet<String>();
        for (var source:env.getPropertySources()) {
            if (!(source instanceof org.springframework.core.env.EnumerablePropertySource<?> enumerable)) continue;
            for (var key:enumerable.getPropertyNames()) {
                String name=key.toLowerCase(Locale.ROOT);
                if (source instanceof org.springframework.core.env.SystemEnvironmentPropertySource) name=name.replace('_','.');
                if (!(name.startsWith("server.") || name.startsWith("spring.datasource.") ||
                    name.startsWith("spring.jpa.") || name.startsWith("spring.mvc."))) continue;
                boolean known=switch(name) {
                    case "spring.datasource.url","spring.datasource.username","spring.datasource.password",
                         "spring.jpa.properties.hibernate.default_batch_fetch_size" -> true;
                    case "server.port" -> "0".equals(env.getProperty(key));
                    case "server.address" -> "127.0.0.1".equals(env.getProperty(key));
                    case "server.servlet.context-path" -> "".equals(env.getProperty(key));
                    case "spring.mvc.servlet.path" -> "/".equals(env.getProperty(key));
                    case "spring.jpa.open-in-view" -> "false".equals(env.getProperty(key));
                    case "spring.jpa.hibernate.ddl-auto" -> "none".equals(env.getProperty(key));
                    case "spring.jpa.hibernate.naming.physical-strategy" ->
                        "org.hibernate.boot.model.naming.PhysicalNamingStrategySnakeCaseImpl".equals(env.getProperty(key));
                    default -> false;
                };
                if (!known) unsupported.add(name);
            }
        }
        return unsupported.isEmpty()?"":"unsupported configuration: "+String.join(", ",unsupported);
    }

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
