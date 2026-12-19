// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.*;
import jakarta.persistence.EntityManagerFactory;
import org.hibernate.engine.spi.SessionFactoryImplementor;
import org.hibernate.event.spi.EventType;
import org.hibernate.persister.entity.AbstractEntityPersister;
import org.springframework.aop.framework.Advised;
import org.springframework.asm.Type;
import org.springframework.context.ApplicationContext;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.orm.ObjectOptimisticLockingFailureException;
import org.springframework.transaction.interceptor.RuleBasedTransactionAttribute;
import org.springframework.transaction.interceptor.TransactionAttribute;
import org.springframework.transaction.interceptor.TransactionInterceptor;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.method.annotation.ExceptionHandlerMethodResolver;
import static org.springframework.asm.Opcodes.*;

// The write lane (🎯T29.4). A controller forwards its arguments unchanged
// to one @Transactional service method, whose body is a straight-line
// program over one Spring Data repository and its entity. The program is
// read from the bytecode by symbolic execution over a closed instruction
// set: anything else (a branch, arithmetic, a call outside the set, a
// second repository) is a named refusal. The runtime (rt/jpa/write.go)
// reproduces what Hibernate 7.4 and Spring Data JPA 4.2 do for each step:
// persistence context, identity inserts, merge, dirty checking and flush
// order. Statements are derived in Go from the mapping facts below and
// checked here against Hibernate's own static mutation SQL.
final class WriteWitness {
    static void require(boolean ok, String why) { ReadWitness.require(ok, why); }

    // A value set on an entity: an argument, or a property of a local.
    record Value(String kind, int index, String property) {}
    // op: new, find (arg -> local), set (local.property = value), save
    // (local -> local), delete (local), deleteById (arg). Locals number
    // entity references in the order the program creates them.
    record Step(String op, int local, int arg, String property, Value value, int result) {}
    record Program(List<Step> steps, int result) {}
    // The statements Hibernate itself generated for the entity, for the
    // Go derivation to be checked against.
    record Mutations(String insert, String update, String delete) {}
    record Write(String method, String path, String controller, String handler, String service, String serviceMethod,
        String repository, List<ReadWitness.Param> params, Program program, Map<String,Integer> failures,
        ReadWitness.Entity entity, Mutations mutations, boolean returnsEntity, List<String> roots) {}

    static final Set<String> REPOSITORY_CALLS = Set.of(
        "save(Ljava/lang/Object;)Ljava/lang/Object;",
        "findById(Ljava/lang/Object;)Ljava/util/Optional;",
        "delete(Ljava/lang/Object;)V",
        "deleteById(Ljava/lang/Object;)V");
    static final Set<Class<?>> SCALARS = Set.of(String.class, Integer.class, Long.class, Boolean.class);
    static final Set<Class<?>> HANDLED = Set.of(NoSuchElementException.class, DataIntegrityViolationException.class,
        org.springframework.dao.OptimisticLockingFailureException.class);

    final ReadWitness witness;
    final ApplicationContext ctx;
    final SessionFactoryImplementor factory;
    WriteWitness(ReadWitness witness) {
        this.witness = witness;
        ctx = witness.ctx;
        factory = witness.factory;
    }

    // One instruction in program order. Body keeps operands in separate
    // lists by kind; walking ops consumes each list in order.
    record Insn(int op, int var, ReadWitness.Call call, String type) {}
    static final Map<Integer,String> NAMES = Map.ofEntries(Map.entry(LDC, "LDC"), Map.entry(ILOAD, "ILOAD"), Map.entry(LLOAD, "LLOAD"),
        Map.entry(IADD, "IADD"), Map.entry(LADD, "LADD"), Map.entry(IMUL, "IMUL"), Map.entry(LMUL, "LMUL"), Map.entry(GOTO, "GOTO"),
        Map.entry(IFEQ, "IFEQ"), Map.entry(IFNE, "IFNE"), Map.entry(IFNULL, "IFNULL"), Map.entry(IFNONNULL, "IFNONNULL"),
        Map.entry(INVOKESTATIC, "INVOKESTATIC"), Map.entry(INVOKEDYNAMIC, "INVOKEDYNAMIC"), Map.entry(ATHROW, "ATHROW"),
        Map.entry(PUTFIELD, "PUTFIELD"), Map.entry(-1, "a try block"));
    static List<Insn> instructions(ReadWitness.Body b) {
        var out = new ArrayList<Insn>();
        int vars = 0, calls = 0, fields = 0, types = 0;
        for (int op : b.ops) {
            switch (op) {
                case ALOAD, ASTORE -> out.add(new Insn(op, b.vars.get(vars++), null, null));
                case GETFIELD -> out.add(new Insn(op, -1, b.fields.get(fields++), null));
                case INVOKEVIRTUAL, INVOKEINTERFACE, INVOKESPECIAL -> out.add(new Insn(op, -1, b.calls.get(calls++), null));
                case NEW, CHECKCAST -> out.add(new Insn(op, -1, null, b.types.get(types++)));
                case DUP, POP, ARETURN, RETURN -> out.add(new Insn(op, -1, null, null));
                default -> throw new UnsupportedOperationException("unsupported instruction "+NAMES.getOrDefault(op, Integer.toString(op))+" in service body");
            }
        }
        require(b.jumps.isEmpty() && b.reference == null && b.lambda == null, "branch or lambda in service body");
        return out;
    }

    // Symbolic stack values.
    sealed interface Sym permits This, Arg, Repo, Local, Lookup, Got {}
    record This() implements Sym {}
    record Arg(int index) implements Sym {}
    record Repo() implements Sym {}
    record Local(int index) implements Sym {}
    record Lookup(int arg) implements Sym {}
    record Got(int local, String property) implements Sym {}

    // A setter or getter of a persistent property, by its exact body.
    String accessor(Class<?> entity, ReadWitness.Call call, boolean setter, Set<String> properties) throws Exception {
        require(call.owner().equals(ReadWitness.owner(entity)), "call outside the entity "+call.owner());
        Method m = call.resolve(entity);
        require(m.getDeclaringClass() == entity && !Modifier.isStatic(m.getModifiers()), "inherited accessor "+m.getName());
        ReadContract.annotations(m);
        var b = new ReadWitness.Body(m);
        String field;
        if (setter) {
            require(b.is(ALOAD, ALOAD, PUTFIELD, RETURN) && b.vars.equals(List.of(0, 1)) && m.getParameterCount() == 1,
                "unsupported setter "+m.getName());
            field = b.fields.get(0).name();
        } else {
            require(b.is(ALOAD, GETFIELD, ARETURN) && b.vars.equals(List.of(0)) && m.getParameterCount() == 0,
                "unsupported getter "+m.getName());
            field = b.fields.get(0).name();
        }
        require(b.fields.get(0).owner().equals(ReadWitness.owner(entity)) && properties.contains(field),
            "accessor of an unmapped field "+field);
        return field;
    }

    Program program(Method service, Class<?> repo, Class<?> entity, AbstractEntityPersister persister,
            ReadWitness.Call repoField, Map<String,Class<?>> types) throws Exception {
        var insns = instructions(new ReadWitness.Body(service));
        int arity = service.getParameterCount();
        var slots = new HashMap<Integer, Sym>();
        slots.put(0, new This());
        for (int i = 0; i < arity; i++) slots.put(i + 1, new Arg(i));
        var stack = new ArrayDeque<Sym>();
        var steps = new ArrayList<Step>();
        var properties = types.keySet();
        String id = persister.getIdentifierPropertyName();
        var created = new HashSet<Integer>();
        int locals = 0;
        Integer result = null;
        for (int i = 0; i < insns.size(); i++) {
            var in = insns.get(i);
            switch (in.op()) {
                case ALOAD -> {
                    require(slots.containsKey(in.var()), "read of an unassigned local");
                    stack.push(slots.get(in.var()));
                }
                case ASTORE -> {
                    var v = stack.pop();
                    require(v instanceof Local && in.var() > arity && !slots.containsKey(in.var()), "unsupported local store");
                    slots.put(in.var(), v);
                }
                case GETFIELD -> {
                    require(stack.pop() instanceof This && in.call().equals(repoField), "unsupported field read "+in.call().name());
                    stack.push(new Repo());
                }
                case NEW -> {
                    require(in.type().equals(ReadWitness.owner(entity)) && i + 2 < insns.size() && insns.get(i + 1).op() == DUP
                        && insns.get(i + 2).op() == INVOKESPECIAL
                        && insns.get(i + 2).call().equals(new ReadWitness.Call(ReadWitness.owner(entity), "<init>", "()V")),
                        "unsupported construction");
                    var ctor = new ReadWitness.Body(entity, "<init>()V");
                    require(ctor.is(ALOAD, INVOKESPECIAL, RETURN) && ctor.calls("java/lang/Object.<init>")
                        && entity.getSuperclass() == Object.class, "entity constructor does more than construct");
                    steps.add(new Step("new", locals, -1, null, null, -1));
                    created.add(locals);
                    stack.push(new Local(locals++));
                    i += 2;
                }
                case INVOKEVIRTUAL, INVOKEINTERFACE -> {
                    var call = in.call();
                    if (call.owner().equals("java/util/Optional")) {
                        require(call.name().equals("orElseThrow") && call.descriptor().equals("()Ljava/lang/Object;")
                            && stack.peek() instanceof Lookup && i + 1 < insns.size() && insns.get(i + 1).op() == CHECKCAST
                            && insns.get(i + 1).type().equals(ReadWitness.owner(entity)), "unsupported Optional use");
                        var lookup = (Lookup)stack.pop();
                        steps.add(new Step("find", locals, lookup.arg(), null, null, -1));
                        stack.push(new Local(locals++));
                        i++;
                    } else if (call.owner().equals(ReadWitness.owner(repo))) {
                        require(in.op() == INVOKEINTERFACE && REPOSITORY_CALLS.contains(call.name()+call.descriptor()),
                            "unsupported repository call "+call.name());
                        var arg = stack.pop();
                        require(stack.pop() instanceof Repo, "repository call on another receiver");
                        switch (call.name()) {
                            case "findById" -> {
                                require(arg instanceof Arg a && types.get(id) == service.getParameterTypes()[a.index()], "findById needs an id argument");
                                stack.push(new Lookup(((Arg)arg).index()));
                            }
                            case "deleteById" -> {
                                require(arg instanceof Arg a && types.get(id) == service.getParameterTypes()[a.index()], "deleteById needs an id argument");
                                steps.add(new Step("deleteById", -1, ((Arg)arg).index(), null, null, -1));
                            }
                            case "delete" -> {
                                require(arg instanceof Local, "delete needs an entity");
                                steps.add(new Step("delete", ((Local)arg).index(), -1, null, null, -1));
                            }
                            default -> {
                                require(arg instanceof Local && i + 1 < insns.size(), "save needs an entity");
                                steps.add(new Step("save", ((Local)arg).index(), -1, null, null, locals));
                                var next = insns.get(i + 1);
                                if (next.op() == POP) i++;
                                else {
                                    require(next.op() == CHECKCAST && next.type().equals(ReadWitness.owner(entity)), "unsupported save result");
                                    stack.push(new Local(locals));
                                    i++;
                                }
                                locals++;
                            }
                        }
                    } else {
                        require(in.op() == INVOKEVIRTUAL, "unsupported call "+call.owner()+"."+call.name());
                        boolean setter = call.descriptor().endsWith(")V");
                        String property = accessor(entity, call, setter, properties);
                        if (setter) {
                            var value = stack.pop();
                            var target = stack.pop();
                            require(target instanceof Local, "setter on a non-entity");
                            int local = ((Local)target).index();
                            Value v;
                            if (value instanceof Arg a) {
                                require(service.getParameterTypes()[a.index()] == types.get(property), "argument type differs from "+property);
                                v = new Value("arg", a.index(), null);
                            } else if (value instanceof Got g) {
                                require(types.get(g.property()) == types.get(property), "property type differs from "+property);
                                v = new Value("get", g.local(), g.property());
                            } else throw new UnsupportedOperationException("unsupported value for "+property);
                            // Only a new entity may be given an identifier: that is
                            // Spring Data's merge of a detached state.
                            require(!property.equals(id) || created.contains(local) && v.kind().equals("arg"), "identifier change");
                            steps.add(new Step("set", local, -1, property, v, -1));
                        } else {
                            var target = stack.pop();
                            require(target instanceof Local, "getter on a non-entity");
                            require(!property.equals(id), "identifier read");
                            stack.push(new Got(((Local)target).index(), property));
                        }
                    }
                }
                case ARETURN -> {
                    var v = stack.pop();
                    require(v instanceof Local && i == insns.size() - 1, "unsupported return value");
                    result = ((Local)v).index();
                }
                case RETURN -> {
                    require(i == insns.size() - 1 && service.getReturnType() == void.class, "unsupported return");
                    result = -1;
                }
                default -> throw new UnsupportedOperationException("unsupported instruction "+in.op());
            }
        }
        require(result != null && stack.isEmpty(), "incomplete service body");
        require(steps.stream().anyMatch(s -> Set.of("save", "delete", "deleteById").contains(s.op()))
            || steps.stream().anyMatch(s -> s.op().equals("set")), "no write in service body");
        return new Program(steps, result);
    }

    // A read-write REQUIRED transaction with no rules, qualifier or timeout.
    static void readWrite(TransactionAttribute tx) {
        require(tx != null && (tx.getQualifier() == null || tx.getQualifier().isEmpty())
            && (!(tx instanceof RuleBasedTransactionAttribute rules) || rules.getRollbackRules().isEmpty())
            && !tx.isReadOnly() && tx.getPropagationBehavior() == TransactionAttribute.PROPAGATION_REQUIRED
            && tx.getIsolationLevel() == TransactionAttribute.ISOLATION_DEFAULT && tx.getTimeout() == TransactionAttribute.TIMEOUT_DEFAULT,
            "need read-write REQUIRED advice");
    }

    // The service bean's only advice is its transaction interceptor.
    void service(Class<?> c, Method m) throws Exception {
        require(c.isAnnotationPresent(org.springframework.stereotype.Service.class), "expected a Spring service");
        ReadContract.annotations(c, org.springframework.stereotype.Service.class, org.springframework.transaction.annotation.Transactional.class);
        ReadContract.annotations(m, org.springframework.transaction.annotation.Transactional.class);
        for (var p : m.getParameters()) ReadContract.annotations(p);
        require(m.getDeclaringClass() == c && Modifier.isPublic(m.getModifiers()) && !Modifier.isStatic(m.getModifiers())
            && !Modifier.isFinal(m.getModifiers()), "unsupported service method");
        Object bean = ctx.getBean(c);
        boolean active = false;
        var seen = Collections.newSetFromMap(new IdentityHashMap<Object, Boolean>());
        while (bean instanceof Advised proxy) {
            require(seen.add(bean) && proxy.getTargetSource().isStatic(), "dynamic or circular proxy");
            for (var advisor : proxy.getAdvisors()) {
                var advice = advisor.getAdvice();
                require(advice.getClass() == TransactionInterceptor.class, "unsupported service advisor "+advice.getClass().getName());
                var interceptor = (TransactionInterceptor)advice;
                var attr = interceptor.getTransactionAttributeSource().getTransactionAttribute(m, c);
                if (attr != null) {
                    require(!active && (interceptor.getTransactionManager() == null
                        || interceptor.getTransactionManager() == ctx.getBean(org.springframework.transaction.PlatformTransactionManager.class)),
                        "unsupported transaction advisor");
                    readWrite(attr);
                    active = true;
                }
            }
            bean = proxy.getTargetSource().getTarget();
        }
        require(bean != null && bean.getClass() == c && active, "service write without transaction advice");
    }

    // The repository's advice for each called method: Spring Data's own
    // interceptors and SimpleJpaRepository's read-write REQUIRED
    // transactions, which join the service's.
    void repository(Class<?> repo, Set<Method> used) throws Exception {
        var info = witness.repositories.getRepositoryInformation(repo).orElseThrow(
            () -> new UnsupportedOperationException("no Spring Data repository"));
        require(info.getRepositoryBaseClass() == org.springframework.data.jpa.repository.support.SimpleJpaRepository.class
            && info.getIdType() == Integer.class && repo.isInterface() && ctx.getBeanNamesForType(repo).length == 1,
            "custom repository or identifier type");
        for (var m : used) {
            require(info.isBaseClassMethod(m) && !info.isCustomMethod(m) && !info.isQueryMethod(m) && !m.isDefault(),
                "repository method is not Spring Data's own "+m.getName());
            ReadContract.repository(repo, m);
        }
        Object bean = ctx.getBean(repo);
        var seen = Collections.newSetFromMap(new IdentityHashMap<Object, Boolean>());
        while (bean instanceof Advised proxy && seen.add(bean)) {
            for (var advisor : proxy.getAdvisors()) {
                var advice = advisor.getAdvice();
                ReadContract.advisor(advice);
                require(!(advice instanceof org.springframework.cache.interceptor.CacheInterceptor), "cached repository write");
                if (advice instanceof TransactionInterceptor interceptor) {
                    for (var m : used) {
                        var attr = interceptor.getTransactionAttributeSource().getTransactionAttribute(m, info.getRepositoryBaseClass());
                        require(attr != null && attr.getPropagationBehavior() == TransactionAttribute.PROPAGATION_REQUIRED,
                            "unsupported repository transaction on "+m.getName());
                        // save and delete join the service's read-write
                        // transaction; a read-only attribute would skip the flush.
                        if (m.getName().equals("save") || m.getName().equals("delete") || m.getName().equals("deleteById"))
                            require(!attr.isReadOnly(), "read-only repository write on "+m.getName());
                    }
                }
            }
            require(proxy.getTargetSource().isStatic(), "dynamic repository target");
            bean = proxy.getTargetSource().getTarget();
        }
        require(bean != null && bean.getClass() == info.getRepositoryBaseClass(), "unsupported repository target");
    }

    // Hibernate settings and listeners that change what a flush sends.
    void session(Class<?> entity, AbstractEntityPersister p) {
        var options = factory.getSessionFactoryOptions();
        // Hibernate's PostgreSQL dialect reports a default batch size of 15,
        // but the mutation executors batch only at the configured
        // hibernate.jdbc.batch_size (default 1), held by the executor
        // service. Each statement is then executed on its own.
        try {
            var executors = factory.getServiceRegistry().requireService(org.hibernate.engine.jdbc.mutation.spi.MutationExecutorService.class);
            require(executors.getClass().getName().equals("org.hibernate.engine.jdbc.mutation.internal.StandardMutationExecutorService"),
                "unsupported mutation executor service");
            var ints = Arrays.stream(executors.getClass().getDeclaredFields()).filter(f -> f.getType() == int.class).toList();
            require(ints.size() == 1, "unrecognised mutation executor service");
            ints.get(0).setAccessible(true);
            require(ints.get(0).getInt(executors) <= 1, "JDBC batching");
        } catch (IllegalAccessException e) { throw new UnsupportedOperationException("unreadable mutation executor service"); }
        require(!options.isOrderInsertsEnabled() && !options.isOrderUpdatesEnabled(), "ordered writes");
        var inspector = options.getStatementInspector();
        require(inspector == null || inspector.getClass().getName().endsWith("EmptyStatementInspector"), "statement inspector");
        require(p.getGenerator().getClass().getName().equals("org.hibernate.id.IdentityGenerator"),
            "need an IDENTITY identifier");
        require(!p.isVersioned() && !p.isDynamicUpdate() && !p.isDynamicInsert() && !p.hasInsertGeneratedProperties()
            && !p.hasUpdateGeneratedProperties() && p.isMutable() && !p.hasNaturalIdentifier() && !p.hasCollections(),
            "unsupported write mapping: version, dynamic SQL, generated values, natural id or collections");
        var registry = factory.getEventEngine().getListenerRegistry();
        var known = new LinkedHashMap<EventType<?>, Set<String>>();
        for (var e : List.<EventType<?>>of(EventType.PERSIST, EventType.MERGE, EventType.DELETE, EventType.FLUSH,
                EventType.AUTO_FLUSH, EventType.FLUSH_ENTITY, EventType.DIRTY_CHECK))
            known.put(e, Set.of("Default"+switch (e.eventName()) {
                case "create" -> "Persist"; case "merge" -> "Merge"; case "delete" -> "Delete"; case "flush" -> "Flush";
                case "auto-flush" -> "AutoFlush"; case "flush-entity" -> "FlushEntity"; case "dirty-check" -> "DirtyCheck";
                default -> "?"; }+"EventListener"));
        // Bean Validation is admitted below only for an unconstrained entity.
        for (var e : List.<EventType<?>>of(EventType.PRE_INSERT, EventType.PRE_UPDATE, EventType.PRE_DELETE, EventType.PRE_UPSERT))
            known.put(e, Set.of("BeanValidationEventListener"));
        for (var entry : known.entrySet()) {
            for (var listener : registry.getEventListenerGroup(entry.getKey()).listeners()) {
                require(entry.getValue().contains(listener.getClass().getSimpleName()), "unsupported Hibernate listener "+listener.getClass().getName());
            }
        }
        for (var event : List.<EventType<?>>of(EventType.POST_INSERT, EventType.POST_UPDATE, EventType.POST_DELETE,
                EventType.POST_COMMIT_INSERT, EventType.POST_COMMIT_UPDATE, EventType.POST_COMMIT_DELETE,
                EventType.POST_UPSERT)) {
            // The standard post-event listeners only dispatch JPA lifecycle
            // callbacks, which ReadContract.entity has shown the entity lacks.
            for (var listener : registry.getEventListenerGroup(event).listeners())
                require(Set.of("org.hibernate.event.internal.PostInsertEventListenerStandardImpl",
                    "org.hibernate.event.internal.PostUpdateEventListenerStandardImpl",
                    "org.hibernate.event.internal.PostDeleteEventListenerStandardImpl",
                    "org.hibernate.event.internal.PostUpsertEventListenerStandardImpl").contains(listener.getClass().getName()),
                    "unsupported Hibernate listener for "+event+": "+listener.getClass().getName());
        }
        // Bean Validation runs on PRE_INSERT and PRE_UPDATE: admit it only
        // for an entity that declares no constraint.
        var validators = ctx.getBeanNamesForType(jakarta.validation.Validator.class);
        for (String name : validators) {
            var v = (jakarta.validation.Validator)ctx.getBean(name);
            require(!v.getConstraintsForClass(entity).isBeanConstrained(), "bean validation on a written entity");
        }
        if (validators.length == 0) {
            try (var vf = jakarta.validation.Validation.buildDefaultValidatorFactory()) {
                require(!vf.getValidator().getConstraintsForClass(entity).isBeanConstrained(), "bean validation on a written entity");
            } catch (jakarta.validation.NoProviderFoundException absent) {}
        }
    }

    // Hibernate's static insert, update and delete for the entity.
    static Mutations mutations(AbstractEntityPersister p) {
        String insert = single(p.getInsertCoordinator().getStaticMutationOperationGroup());
        String update = single(p.getUpdateCoordinator().getStaticMutationOperationGroup());
        String delete = single(p.getDeleteCoordinator().getStaticMutationOperationGroup());
        return new Mutations(insert, update, delete);
    }
    static String single(org.hibernate.sql.model.MutationOperationGroup group) {
        require(group != null && group.getNumberOfOperations() == 1, "unsupported mutation group");
        var op = group.getSingleOperation();
        require(op instanceof org.hibernate.sql.model.jdbc.JdbcMutationOperation, "unsupported mutation operation");
        return ((org.hibernate.sql.model.jdbc.JdbcMutationOperation)op).getSqlString();
    }

    // The controller's exception handlers decide each failure's status.
    // roots receives the handler methods, which closure must not walk again.
    Map<String,Integer> failures(Class<?> controller, Program program, Class<?> entity, Set<String> roots) throws Exception {
        ReadContract.annotations(controller, RestController.class, org.springframework.stereotype.Controller.class, RequestMapping.class);
        var binders = org.springframework.core.MethodIntrospector.selectMethods(controller,
            org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.INIT_BINDER_METHODS);
        var models = org.springframework.core.MethodIntrospector.selectMethods(controller,
            org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.MODEL_ATTRIBUTE_METHODS);
        require(binders.isEmpty() && models.isEmpty(), "@InitBinder or @ModelAttribute on a write controller");
        require(ctx.getBeansWithAnnotation(ControllerAdvice.class).isEmpty(), "unmodelled @ControllerAdvice");
        require(controller.isAnnotationPresent(RestController.class), "need a @RestController");
        var handlers = org.springframework.core.MethodIntrospector.selectMethods(controller,
            (org.springframework.util.ReflectionUtils.MethodFilter)m ->
                org.springframework.core.annotation.AnnotationUtils.findAnnotation(m, ExceptionHandler.class) != null);
        for (var m : handlers) {
            var handler = AnnotatedElementUtils.findMergedAnnotation(m, ExceptionHandler.class);
            var status = AnnotatedElementUtils.findMergedAnnotation(m, ResponseStatus.class);
            ReadContract.annotations(m, ExceptionHandler.class, ResponseStatus.class);
            require(handler != null && handler.value().length == 1 && HANDLED.contains(handler.value()[0]) && handler.produces().length == 0
                && status != null && status.reason().isEmpty() && status.code().is4xxClientError() && m.getDeclaringClass() == controller
                && Modifier.isPublic(m.getModifiers()) && m.getParameterCount() == 0 && m.getReturnType() == void.class
                && new ReadWitness.Body(m).is(RETURN), "unsupported @ExceptionHandler "+m);
        }
        var resolver = new ExceptionHandlerMethodResolver(controller);
        var raised = new LinkedHashMap<String, List<Throwable>>();
        raised.put("integrity", List.of(new DataIntegrityViolationException("x"), new DuplicateKeyException("x")));
        if (program.steps().stream().anyMatch(s -> s.op().equals("find")))
            raised.put("missing", List.of(new NoSuchElementException("No value present")));
        // A merge happens when save meets a state that was given an
        // identifier; only then can it be stale (delete finds first).
        var identified = new HashSet<Integer>();
        for (var s : program.steps())
            if (s.op().equals("set") && s.property().equals(factory.getMappingMetamodel().getEntityDescriptor(entity).getIdentifierPropertyName()))
                identified.add(s.local());
        if (program.steps().stream().anyMatch(s -> s.op().equals("save") && identified.contains(s.local())))
            raised.put("stale", List.of(new ObjectOptimisticLockingFailureException(entity, 1)));
        var out = new TreeMap<String,Integer>();
        for (var entry : raised.entrySet()) {
            Method chosen = null;
            for (var ex : entry.getValue()) {
                var m = resolver.resolveMethodByThrowable(ex);
                require(m != null, "unhandled write failure "+entry.getKey()+" ("+ex.getClass().getSimpleName()+")");
                require(chosen == null || chosen.equals(m), "failure "+entry.getKey()+" resolves to two handlers");
                chosen = m;
            }
            out.put(entry.getKey(), AnnotatedElementUtils.findMergedAnnotation(chosen, ResponseStatus.class).code().value());
            roots.add(ReadWitness.owner(chosen.getDeclaringClass())+"#"+ReadWitness.key(chosen));
        }
        return out;
    }

    Write resolve(String httpMethod, String path, Method endpoint) throws Exception {
        require(witness.supportedSession, "need open-in-view off, no lazy loads outside transactions or second-level cache");
        require(Set.of("POST", "PUT", "PATCH", "DELETE").contains(httpMethod), "unsupported HTTP method");
        Class<?> c = endpoint.getDeclaringClass();
        ReadContract.annotations(endpoint, PostMapping.class, PutMapping.class, PatchMapping.class, DeleteMapping.class, ResponseBody.class);
        for (var p : endpoint.getParameters()) ReadContract.annotations(p, RequestParam.class, PathVariable.class);
        require(Modifier.isPublic(endpoint.getModifiers()) && !Modifier.isStatic(endpoint.getModifiers()), "unsupported handler");
        require(!AnnotatedElementUtils.hasAnnotation(endpoint, ResponseStatus.class)
            && !AnnotatedElementUtils.hasAnnotation(endpoint, org.springframework.transaction.annotation.Transactional.class)
            && !c.isAnnotationPresent(org.springframework.transaction.annotation.Transactional.class), "status or transaction on the handler");
        Object controller = ctx.getBean(c);
        require(!(controller instanceof Advised), "advised controller");
        var params = new ArrayList<ReadWitness.Param>();
        for (var p : endpoint.getParameters()) {
            require(SCALARS.contains(p.getType()), "unsupported parameter type "+p.getType().getSimpleName());
            params.add(ReadWitness.Param.of(p));
        }
        // The controller forwards every argument, in order, to one service.
        var b = new ReadWitness.Body(endpoint);
        var expected = new ArrayList<>(List.of(ALOAD, GETFIELD));
        var slots = new ArrayList<>(List.of(0));
        for (int i = 0; i < endpoint.getParameterCount(); i++) { expected.add(ALOAD); slots.add(i + 1); }
        expected.add(INVOKEVIRTUAL);
        expected.add(endpoint.getReturnType() == void.class ? RETURN : ARETURN);
        require(b.ops.equals(expected) && b.vars.equals(slots) && b.calls.size() == 1 && b.fields.size() == 1, "unsupported controller body");
        var field = c.getDeclaredField(b.fields.get(0).name());
        field.setAccessible(true);
        Class<?> serviceType = field.getType();
        require(b.fields.get(0).owner().equals(ReadWitness.owner(c)) && ctx.getBeanNamesForType(serviceType).length == 1
            && field.get(controller) == ctx.getBean(serviceType), "unresolved service");
        var invoke = b.calls.get(0);
        Method method = invoke.resolve(serviceType);
        require(invoke.owner().equals(ReadWitness.owner(serviceType)) && Arrays.equals(method.getParameterTypes(), endpoint.getParameterTypes())
            && method.getReturnType() == endpoint.getReturnType(), "unsupported service signature");
        Class<?> target = ctx.getBean(serviceType) instanceof Advised a ? a.getTargetSource().getTargetClass() : serviceType;
        require(target == serviceType, "service proxy of another class");
        service(serviceType, method);
        // The service's single repository.
        var sb = new ReadWitness.Body(method);
        var repoFields = sb.fields.stream().distinct().toList();
        require(repoFields.size() == 1, "need exactly one repository");
        var repoField = repoFields.get(0);
        var rf = serviceType.getDeclaredField(repoField.name());
        rf.setAccessible(true);
        Class<?> repo = rf.getType();
        Object serviceBean = ctx.getBean(serviceType);
        while (serviceBean instanceof Advised a) serviceBean = a.getTargetSource().getTarget();
        require(repoField.owner().equals(ReadWitness.owner(serviceType)) && rf.get(serviceBean) == ctx.getBean(repo), "unresolved repository");
        var info = witness.repositories.getRepositoryInformation(repo).orElseThrow(
            () -> new UnsupportedOperationException("no Spring Data repository"));
        Class<?> entity = info.getDomainType();
        ReadContract.session(ctx, factory);
        var model = witness.new Model(entity);
        var described = model.describe();
        require(model.role == null && model.computed.isEmpty() && described.transientFlag().isEmpty(), "entity with relations or computed properties");
        var persister = model.entity;
        session(entity, persister);
        var types = new LinkedHashMap<String, Class<?>>();
        types.put(persister.getIdentifierPropertyName(), Integer.class);
        for (String name : persister.getPropertyNames()) types.put(name, persister.getPropertyType(name).getReturnedClass());
        var program = program(method, repo, entity, persister, repoField, types);
        var used = new HashSet<Method>();
        for (var call : sb.calls) if (call.owner().equals(ReadWitness.owner(repo))) used.add(call.resolve(repo));
        repository(repo, used);
        if (program.result() >= 0) witness.responseWriter(entity, false, List.of());
        var roots = new TreeSet<String>();
        var failures = failures(c, program, entity, roots);
        // Arguments used as identifiers must be present: a required path
        // variable or request parameter.
        for (var s : program.steps()) {
            if (s.arg() >= 0) require(params.get(s.arg()).required(), "optional identifier argument");
        }
        return new Write(httpMethod, path, ReadWitness.owner(c), ReadWitness.key(endpoint), ReadWitness.owner(serviceType),
            ReadWitness.key(method), ReadWitness.owner(repo), params, program, failures, described, mutations(persister),
            program.result() >= 0, List.copyOf(roots));
    }
}
