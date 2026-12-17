// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.*;
import java.lang.reflect.Method;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.*;
import java.util.jar.JarFile;
import jakarta.persistence.EntityManagerFactory;
import org.hibernate.LazyInitializationException;
import org.hibernate.engine.spi.SessionFactoryImplementor;
import org.hibernate.persister.collection.AbstractCollectionPersister;
import org.hibernate.persister.entity.AbstractEntityPersister;
import org.springframework.aop.framework.Advised;
import org.springframework.asm.*;
import org.springframework.boot.SpringApplication;
import org.springframework.cache.interceptor.*;
import org.springframework.context.ApplicationContext;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.data.repository.core.support.*;
import org.springframework.data.repository.query.parser.*;
import org.springframework.data.repository.support.Repositories;
import org.springframework.transaction.interceptor.*;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;

import static org.springframework.asm.Opcodes.*;

// Hibernate 6.6 and 7.4 / Spring Data JPA 3.5 and 4.2. Never invoke a repository or handler.
// Only complete bytecode shapes are admitted. Unknown instructions are fatal
// to that route, including branches around otherwise familiar calls.
public class ReadWitness {
    static void require(boolean condition, String reason) {
        if (!condition) throw new UnsupportedOperationException(reason);
    }

    static String single(String[] names) {
        require(names.length == 1, "composite mapping");
        return names[0];
    }

    static String owner(Class<?> c) { return Type.getInternalName(c); }
    static String key(Method m) { return m.getName() + Type.getMethodDescriptor(m); }

    record Call(String owner, String name, String descriptor) {
        Method resolve(Class<?> c) {
            for (var method : c.getMethods()) {
                if (key(method).equals(name + descriptor)) return method;
            }
            throw new UnsupportedOperationException("unresolved call " + this);
        }
    }

    static class Body extends MethodVisitor {
        List<Integer> ops = new ArrayList<>();
        List<Call> calls = new ArrayList<>();
        List<Call> fields = new ArrayList<>();
        List<Object> constants = new ArrayList<>();
        List<Integer> vars = new ArrayList<>();
        List<String> types = new ArrayList<>();
        List<Label> jumps = new ArrayList<>();
        Map<Label,Integer> labels = new HashMap<>();
        Handle reference;

        Body(Method method) throws IOException {
            super(ASM9);
            var c = method.getDeclaringClass();
            try (var stream = c.getResourceAsStream("/" + owner(c) + ".class")) {
                new ClassReader(stream).accept(new ClassVisitor(ASM9) {
                    public MethodVisitor visitMethod(int access, String name, String desc, String sig, String[] errors) {
                        return (name + desc).equals(key(method)) ? Body.this : null;
                    }
                }, ClassReader.SKIP_DEBUG | ClassReader.SKIP_FRAMES);
            }
        }

        public void visitInsn(int op) { ops.add(op); }
        public void visitTypeInsn(int op, String type) { ops.add(op); types.add(type); }
        public void visitVarInsn(int op, int slot) { ops.add(op); vars.add(slot); }
        public void visitFieldInsn(int op, String c, String n, String d) { ops.add(op); fields.add(new Call(c,n,d)); }
        public void visitMethodInsn(int op, String c, String n, String d, boolean itf) { ops.add(op); calls.add(new Call(c,n,d)); }
        public void visitLabel(Label l) { labels.put(l, ops.size()); }
        public void visitJumpInsn(int op, Label label) { ops.add(op); jumps.add(label); }
        public void visitLdcInsn(Object c) { ops.add(LDC); constants.add(c); }
        public void visitInvokeDynamicInsn(String n, String d, Handle h, Object... args) {
            ops.add(INVOKEDYNAMIC);
            if (h.getOwner().equals("java/lang/invoke/LambdaMetafactory") && h.getName().equals("metafactory")
                    && args.length == 3 && args[1] instanceof Handle ref && ref.getTag() == H_INVOKEVIRTUAL)
                reference = ref;
        }
        public void visitIntInsn(int op,int v) { ops.add(op); }
        public void visitIincInsn(int slot,int delta) { ops.add(IINC); }
        public void visitLookupSwitchInsn(Label d,int[] keys,Label[] l) { ops.add(LOOKUPSWITCH); }
        public void visitTableSwitchInsn(int min,int max,Label d,Label... l) { ops.add(TABLESWITCH); }
        public void visitMultiANewArrayInsn(String d,int n) { ops.add(MULTIANEWARRAY); }
        public void visitTryCatchBlock(Label s, Label e, Label h, String t) { ops.add(-1); }

        boolean is(Integer... pattern) { return ops.equals(List.of(pattern)); }
        boolean calls(String... methods) {
            return calls.stream().map(c -> c.owner+"."+c.name).toList().equals(List.of(methods));
        }
        String collection(String impl) {
            if (is(ALOAD,GETFIELD,ARETURN) && vars.equals(List.of(0))) return fields.get(0).name;
            require(is(ALOAD,GETFIELD,IFNONNULL,ALOAD,NEW,DUP,INVOKESPECIAL,PUTFIELD,ALOAD,GETFIELD,ARETURN)
                && labels.get(jumps.get(0)) == 8 && vars.equals(List.of(0,0,0))
                && fields.stream().distinct().count() == 1 && types.equals(List.of(impl))
                && calls(impl+".<init>"), "unsupported collection getter");
            return fields.get(0).name;
        }
    }

    final ApplicationContext ctx;
    final Repositories repositories;
    final JsonProperties json;
    final boolean supportedSession;
    final SessionFactoryImplementor factory;

    ReadWitness(ApplicationContext ctx) {
        this.ctx = ctx;
        repositories = new Repositories(ctx);
        json = new JsonProperties(ctx);
        factory = ctx.getBean(EntityManagerFactory.class).unwrap(SessionFactoryImplementor.class);
        require(factory.getJdbcServices().getDialect().getClass().getName().equals("org.hibernate.dialect.PostgreSQLDialect")
            && factory.getJdbcServices().getDialect().getVersion().getMajor() == 16, "need PostgreSQL 16");
        supportedSession = "false".equals(ctx.getEnvironment().getProperty("spring.jpa.open-in-view"))
             && !factory.getSessionFactoryOptions().isInitializeLazyStateOutsideTransactionsEnabled()
             && !factory.getSessionFactoryOptions().isSecondLevelCacheEnabled();
    }

    Map<String,Method> getters(Class<?> type) throws Exception { return json.getters(type); }

    // Column and JSON property names are deliberately separate. The id is
    // decoded first even when a different property sorts before it.
    record Column(String property, String sql, String json) {}
    record Entity(String className, String table, String alias, List<Column> columns, String transientFlag) {}
    record Relation(String role, String table, String alias, String ownerKey, String elementKey,
                    int batch, boolean lazy, Entity child, String json, String count, String sort) {}

    class Model {
        final Class<?> type;
        final AbstractEntityPersister entity;
        String role;
        Map<String,Method> computed = new TreeMap<>();

        Model(Class<?> type) {
            this.type = type;
            entity = (AbstractEntityPersister)factory.getMappingMetamodel().getEntityDescriptor(type);
        }

        Entity describe() throws Exception {
            ReadContract.entity(type,factory);
            require(entity.getIdentifierType().getReturnedClass()==Integer.class && !entity.isInherited()
                && !entity.hasSubclasses() && !entity.hasFormulaProperties() && !entity.hasWhereRestrictions()
                && entity.getTableNames().length==1, "need a single unfiltered table and Integer id");
            var names = new HashMap<String,String>();
            String flag = "";
            for (var prop : getters(type).entrySet()) {
                var body = new Body(prop.getValue());
                if (body.is(ALOAD,GETFIELD,ARETURN) && body.vars.equals(List.of(0))) {
                    require(names.put(body.fields.get(0).name, prop.getKey())==null, "duplicate property");
                } else if (body.is(ALOAD,GETFIELD,IFNONNULL,ICONST_1,GOTO,ICONST_0,IRETURN)
                        && body.labels.get(body.jumps.get(0))==5 && body.labels.get(body.jumps.get(1))==6
                        && body.fields.get(0).name.equals(entity.getIdentifierPropertyName()) && flag.isEmpty()) {
                    flag = prop.getKey();
                } else computed.put(prop.getKey(),prop.getValue());
            }
            var cols = new ArrayList<Column>();
            String id = entity.getIdentifierPropertyName();
            cols.add(new Column(id,single(entity.getIdentifierColumnNames()),names.remove(id)));
            for (String name : entity.getPropertyNames()) {
                var t = entity.getPropertyType(name);
                if (t.isCollectionType()) {
                    require(role==null && t.getReturnedClass()==Set.class, "only one set role supported");
                    role = name;
                    continue;
                }
                require(t.getReturnedClass()==String.class && !t.isAssociationType(), "unsupported scalar "+name);
                ReadContract.scalar(entity,name,String.class);
                cols.add(new Column(name,single(entity.getPropertyColumnNames(name)),names.remove(name)));
            }
            require(names.isEmpty() && cols.stream().allMatch(c -> c.json!=null), "unmapped or hidden scalar");
            return new Entity(owner(type),entity.getRootTableName(), entity.getSqlAliasStem(),cols,flag);
        }

        void source(Call call) throws Exception {
            require(call.owner.equals(owner(type)) && call.descriptor.equals("()Ljava/util/Set;")
                && new Body(type.getDeclaredMethod(call.name)).collection("java/util/HashSet").equals(role),
                "unexpected collection source");
        }

        Relation relation() throws Exception {
            if (role==null) {
                require(computed.isEmpty(),"unsupported computed getter");
                return null;
            }
            var link = (AbstractCollectionPersister)factory.getMappingMetamodel()
                .getCollectionDescriptor(entity.getEntityName()+"."+role);
            require(link.isManyToMany() && !link.isInverse() && !link.hasWhereRestrictions()
                && !link.hasOrdering() && !link.hasManyToManyOrdering(),
                "unsupported association loader");
            var child = new Model(link.getElementPersister().getMappedClass());
            var value = child.describe();
            require(child.role==null && child.computed.isEmpty(),"nested association or computed child");
            String json="", count="", sort="";
            for (var prop : computed.entrySet()) {
                var b = new Body(prop.getValue());
                if (b.is(ALOAD,INVOKEVIRTUAL,INVOKEINTERFACE,IRETURN) && count.isEmpty()
                    && b.calls.get(1).equals(new Call("java/util/Set","size","()I"))) {
                    source(b.calls.get(0));
                    count=prop.getKey();
                } else {
                    require(b.is(ALOAD,INVOKEVIRTUAL,INVOKEINTERFACE,INVOKEDYNAMIC,INVOKESTATIC,
                        INVOKEINTERFACE,INVOKESTATIC,INVOKEINTERFACE,CHECKCAST,ARETURN)
                        && b.reference!=null && json.isEmpty() && b.calls(owner(type)+"."+b.calls.get(0).name,
                            "java/util/Set.stream","java/util/Comparator.comparing","java/util/stream/Stream.sorted",
                            "java/util/stream/Collectors.toList","java/util/stream/Stream.collect"),"unsupported getter "+prop.getKey());
                    source(b.calls.get(0));
                    var getter = new Call(b.reference.getOwner(), b.reference.getName(), b.reference.getDesc()).resolve(child.type);
                    require(getter.getReturnType()==String.class, "non-text sort");
                    for (var entry : getters(child.type).entrySet()) {
                        if (entry.getValue().equals(getter)) sort=entry.getKey();
                    }
                    require(!sort.isEmpty(),"unmapped sort");
                    json=prop.getKey();
                }
            }
            require(!link.isLazy() || computed.isEmpty(),"lazy serialization outside transaction");
            return new Relation(link.getRole(),link.getTableName(),link.getAttributeMapping().getSqlAliasStem(),
                single(link.getKeyColumnNames()),single(link.getElementColumnNames()),Math.max(1,link.getBatchSize()),
                link.isLazy(),value,json,count,sort);
        }
    }
    record Failure(int status, String typeKey, String messageKey) {}
    Failure failure(Class<?> c) throws Exception {
        for (var m : c.getDeclaredMethods()) {
            var ex=m.getAnnotation(ExceptionHandler.class);
            var status=m.getAnnotation(ResponseStatus.class);
            if (ex==null || status==null || !Arrays.equals(ex.value(),new Class<?>[]{LazyInitializationException.class})) continue;
            var b=new Body(m);
            if (b.is(LDC,ALOAD,INVOKEVIRTUAL,INVOKEVIRTUAL,LDC,ALOAD,INVOKEVIRTUAL,INVOKESTATIC,ARETURN)
                && b.calls("java/lang/Object.getClass","java/lang/Class.getName",
                    "org/hibernate/LazyInitializationException.getMessage","java/util/Map.of")
                && b.vars.equals(List.of(1,1)) && c.isAnnotationPresent(RestController.class))
                return new Failure(AnnotatedElementUtils.findMergedAnnotation(m,ResponseStatus.class).code().value(),
                    (String)b.constants.get(0),(String)b.constants.get(1));
        }
        throw new UnsupportedOperationException("unmodelled detached access handler");
    }

    record Route(String path, String controller, String handler, String repository, String call,
        String kind, String argument, String pageSize, boolean required, String predicate, String order, boolean descending,
        String wrapper, boolean size, boolean inside, Failure failure, String cache, Entity root, Relation relation) {}

    static void readOnly(TransactionAttribute tx) {
        require(tx!=null && (tx.getQualifier()==null || tx.getQualifier().isEmpty())
            && (!(tx instanceof RuleBasedTransactionAttribute rules) || rules.getRollbackRules().isEmpty())
            && tx.isReadOnly() && tx.getPropagationBehavior()==TransactionAttribute.PROPAGATION_REQUIRED
            && tx.getIsolationLevel()==TransactionAttribute.ISOLATION_DEFAULT && tx.getTimeout()==TransactionAttribute.TIMEOUT_DEFAULT,
            "need read-only REQUIRED advice");
    }

    Route resolve(String path, Method method) throws Exception {
        require(supportedSession, "need open-in-view off, no lazy loads outside transactions or second-level cache");
        Class<?> c = method.getDeclaringClass();
        require(AnnotatedElementUtils.hasAnnotation(c,ResponseBody.class) ||
            AnnotatedElementUtils.hasAnnotation(method,ResponseBody.class), "view, not a response body");
        ReadContract.controller(ctx,c,method);
        var b=new Body(method);
        String wrapper="";
        boolean size=b.is(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,INVOKEVIRTUAL,CHECKCAST,INVOKEVIRTUAL,INVOKEINTERFACE,IRETURN);
        boolean one=b.is(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,ACONST_NULL,INVOKEVIRTUAL,CHECKCAST,ARETURN);
        boolean wrap=b.is(NEW,DUP,INVOKESPECIAL,ASTORE,ALOAD,INVOKEVIRTUAL,ALOAD,GETFIELD,INVOKEINTERFACE,INVOKEINTERFACE,POP,ALOAD,ARETURN);
        boolean page=b.is(ALOAD,GETFIELD,ILOAD,ILOAD,INVOKESTATIC,INVOKEINTERFACE,ARETURN);
        if (page) {
            require(b.vars.equals(List.of(0,1,2)) && Arrays.equals(method.getParameterTypes(),new Class<?>[]{int.class,int.class})
                && b.calls.get(0).equals(new Call("org/springframework/data/domain/PageRequest","of",
                    "(II)Lorg/springframework/data/domain/PageRequest;"))
                && method.getReturnType()==org.springframework.data.domain.Page.class,"unsupported PageRequest");
        } else if (wrap) {
            var result=method.getReturnType();
            ReadContract.annotations(result);
            var prop=getters(result);
            require(prop.size()==1 && b.types.equals(List.of(owner(result))) && b.vars.equals(List.of(1,1,0,1))
                && b.calls.get(0).equals(new Call(owner(result),"<init>","()V"))
                && b.calls.get(3).equals(new Call("java/util/List","addAll","(Ljava/util/Collection;)Z")), "unsupported result wrapper");
            wrapper=prop.keySet().iterator().next();
            var getter=prop.get(wrapper);
            require(b.calls.get(1).resolve(result).equals(getter),"different list property");
            new Body(getter).collection("java/util/ArrayList");
        } else {
            require((size || one || b.is(ALOAD,GETFIELD,INVOKEINTERFACE,ARETURN)
                || b.is(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,ARETURN)) &&
                b.vars.equals(method.getParameterCount()==0 ? List.of(0) : List.of(0,1)), "unsupported controller body");
        }
        Call call=b.calls.get(wrap?2:page?1:0);
        Class<?> repo=c.getDeclaredField(b.fields.get(0).name).getType();
        require(call.owner.equals(owner(repo)) && repo.isInterface() && ctx.getBeanNamesForType(repo).length==1,
            "ambiguous repository receiver");
        var info=repositories.getRepositoryInformation(repo).orElseThrow(
            () -> new UnsupportedOperationException("no Spring Data repository"));
        var target=info.getRepositoryBaseClass();
        var m=call.resolve(repo);
        require(!m.isDefault(), "default repository method");
        require(target==org.springframework.data.jpa.repository.support.SimpleJpaRepository.class
            && !info.isCustomMethod(m) && info.getIdType()==Integer.class
            && (page?m.getParameterCount()==1:method.getParameterCount()==m.getParameterCount()), "custom repository or unsupported signature");
        ReadContract.repository(repo,m);
        ReadContract.session(ctx,factory);
        var model=new Model(info.getDomainType());
        var entity=model.describe();
        var rel=model.relation();

        var tx=ctx.getBean(TransactionAttributeSource.class);
        var outer=tx.getTransactionAttribute(method,c);
        if (outer!=null) readOnly(outer);
        String cache="";
        var source=ctx.getBeanProvider(CacheOperationSource.class).getIfAvailable();
        var caches=source==null?null:source.getCacheOperations(m,repo);
        if (caches!=null && !caches.isEmpty()) {
            require(caches.size()==1 && caches.iterator().next() instanceof CacheableOperation
                && m.getParameterCount()==0 && outer==null,"unsupported cache advice");
            var op=(CacheableOperation)caches.iterator().next();
            require(op.getCacheNames().size()==1 && op.getKey().isEmpty() && op.getCondition().isEmpty()
                && op.getUnless().isEmpty() && !op.isSync() && op.getKeyGenerator().isEmpty()
                && op.getCacheManager().isEmpty() && op.getCacheResolver().isEmpty(),"nondefault cache key or provider");
            require(ctx.getBean(org.springframework.cache.CacheManager.class).getClass()
                ==org.springframework.cache.concurrent.ConcurrentMapCacheManager.class,"unsupported cache manager");
            cache=op.getCacheNames().iterator().next();
        }

        // Verify what the proxy actually selected. A parsed method name alone
        // would misclassify a named or annotated query as a derived one.
        boolean declared=false, derived=false, transactional=false, cacheAdvice=false;
        Object bean=ctx.getBean(repo);
        var seen=Collections.newSetFromMap(new IdentityHashMap<Object,Boolean>());
        while (bean instanceof Advised proxy && seen.add(bean)) {
            for (var advisor:proxy.getAdvisors()) {
                var advice=advisor.getAdvice();
                ReadContract.advisor(advice);
                if (advice instanceof CacheInterceptor) {
                    require(!transactional,"cache inside transaction");
                    cacheAdvice=true;
                }
                if (advice instanceof TransactionInterceptor interceptor) {
                    var attr=interceptor.getTransactionAttributeSource().getTransactionAttribute(m,target);
                    if (attr!=null) {readOnly(attr); transactional=true;}
                }
                if (advice.getClass().getName().equals("org.springframework.data.repository.core.support.QueryExecutorMethodInterceptor")) {
                    var field=advice.getClass().getDeclaredField("queries");
                    field.setAccessible(true);
                    Object selected=((Map<?,?>)field.get(advice)).get(m);
                    if (selected!=null) {
                        var implementation=selected.getClass().getName();
                        declared=implementation.equals("org.springframework.data.jpa.repository.query.SimpleJpaQuery");
                        derived=implementation.equals("org.springframework.data.jpa.repository.query.PartTreeJpaQuery");
                        require(declared || derived,"unsupported selected query "+selected.getClass().getSimpleName());
                    }
                }
            }
            require(proxy.getTargetSource().isStatic(),"dynamic repository target");
            bean=proxy.getTargetSource().getTarget();
        }
        require(bean!=null && bean.getClass()==target,"unsupported repository target");
        require(transactional,"missing repository transaction");
        require(cache.isEmpty() || cacheAdvice, "inactive cache advice");
        String kind, argument="", pageSize="", predicate="", order="";
        boolean required=false,descending=false;
        if (m.getParameterCount()>0) {
            var arg=AnnotatedElementUtils.findMergedAnnotation(method.getParameters()[0],RequestParam.class);
            require(arg!=null && !arg.value().isEmpty() && arg.defaultValue().equals(ValueConstants.DEFAULT_NONE),"unsupported parameter");
            argument=arg.value();
            required=arg.required();
        }
        if (declared) {
            require(!page && !size && !one && !wrap && required && m.getReturnType()==List.class
                && info.isQueryMethod(m) && m.getParameterCount()==1 && m.getParameterTypes()[0]==String.class
                && method.getParameterTypes()[0]==String.class, "unsupported declared query signature");
            var read=DeclaredRead.resolve(factory,m,model.type);
            kind="jpql";
            predicate=read.predicate();
            order=read.order();
            descending=read.descending();
        } else if (page) {
            var limit=AnnotatedElementUtils.findMergedAnnotation(method.getParameters()[1],RequestParam.class);
            require(required && limit!=null && limit.required() && !limit.value().isEmpty() && !limit.value().equals(argument)
                && limit.defaultValue().equals(ValueConstants.DEFAULT_NONE)
                && info.isBaseClassMethod(m) && key(m).equals("findAll(Lorg/springframework/data/domain/Pageable;)Lorg/springframework/data/domain/Page;")
                && (rel==null || rel.lazy) && !derived && !declared,"unsupported paginated findAll");
            require(ctx.getEnvironment().getProperty("spring.data.web.pageable.serialization-mode","direct").equalsIgnoreCase("direct")
                && json.directPages(),"unsupported page serialization");
            pageSize=limit.value();
            kind="page";
        } else if (one || size) {
            require(info.isBaseClassMethod(m) && key(m).equals("findById(Ljava/lang/Object;)Ljava/util/Optional;")
                && b.types.equals(List.of(owner(model.type))) && method.getParameterTypes()[0]==Integer.class && required
                && (rel==null || rel.lazy), "unsupported identifier lookup or eager join");
            kind="id";
            if (size) {
                require(rel!=null && b.calls.get(1).equals(new Call("java/util/Optional","orElseThrow","()Ljava/lang/Object;"))
                    && b.calls.get(3).equals(new Call("java/util/Set","size","()I")), "unsupported lazy access");
                model.source(b.calls.get(2));
            } else require(b.calls.get(1).equals(new Call("java/util/Optional","orElse","(Ljava/lang/Object;)Ljava/lang/Object;")),
                "unsupported Optional adaptation");
        } else {
            require(m.getReturnType()==List.class || m.getReturnType()==Collection.class,"unsupported result type");
            if (m.getName().equals("findAll") && m.getParameterCount()==0 && info.isBaseClassMethod(m)) {
                kind="all";
            } else {
                require(derived && info.isQueryMethod(m) && m.getParameterCount()==1 && m.getParameterTypes()[0]==String.class
                    && method.getParameterTypes()[0]==String.class,"expected single text PartTree argument");
                var tree=new PartTree(m.getName(),model.type);
                var parts=tree.getParts().toList();
                require(!tree.isDistinct() && !tree.isCountProjection() && !tree.isExistsProjection() && !tree.isDelete()
                    && !tree.isLimiting() && parts.size()==1 && parts.get(0).getType()==Part.Type.SIMPLE_PROPERTY
                    && parts.get(0).shouldIgnoreCase()==Part.IgnoreCaseType.NEVER && tree.getSort().toList().size()<=1,
                    "unsupported derived predicate or sort");
                kind="derived";
                predicate=parts.get(0).getProperty().toDotPath();
                for (var sort:tree.getSort()) {
                    order=sort.getProperty();
                    descending=sort.isDescending();
                }
            }
        }
        return new Route(path,owner(c),key(method),owner(repo),call.name+call.descriptor,kind,argument,pageSize,required,
            predicate,order,descending,wrapper,size,outer!=null,size && outer==null?failure(c):null,cache,entity,rel);
    }

    static String profile(ApplicationContext ctx) {
        var profiles=ctx.getEnvironment().getActiveProfiles();
        return String.join(",",profiles.length==0?ctx.getEnvironment().getDefaultProfiles():profiles);
    }

    public static void main(String[] args) throws Exception {
        var archive=Path.of(System.getProperty("app.jar"));
        String main;
        List<String> libs;
        try (var jar = new JarFile(archive.toFile())) {
            libs = jar.getEntry("BOOT-INF/lib/spring-data-jpa-3.5.13.jar") != null
                ? List.of("spring-data-jpa-3.5.13","spring-data-commons-3.5.13","spring-jdbc-6.2.19","hibernate-core-6.6.53.Final","postgresql-42.7.15")
                : List.of("spring-data-jpa-4.2.0","spring-data-commons-4.2.0","spring-jdbc-7.1.0","hibernate-core-7.4.15.Final","postgresql-42.7.14");
            for (String lib : libs) {
                require(jar.getEntry("BOOT-INF/lib/"+lib+".jar")!=null,"unmeasured provider, require "+lib);
            }
            main=jar.getManifest().getMainAttributes().getValue("Start-Class");
        }
        var digest=MessageDigest.getInstance("SHA-256");
        try (var in=new java.security.DigestInputStream(Files.newInputStream(archive),digest)) {
            in.transferTo(OutputStream.nullOutputStream());
        }
        try (var ctx=SpringApplication.run(Class.forName(main),args)) {
            var witness=new ReadWitness(ctx);
            var mvc=ctx.getBean("requestMappingHandlerMapping",RequestMappingHandlerMapping.class);
            var routes=new TreeMap<String,Route>();
            var denied=new TreeMap<String,String>();
            for (var entry:mvc.getHandlerMethods().entrySet()) {
                var mapping=entry.getKey();
                var method=entry.getValue().getMethod();
                if (!mapping.getMethodsCondition().getMethods().equals(Set.of(RequestMethod.GET))) continue;
                for (var path:mapping.getPatternValues()) {
                    if (denied.containsKey(path) || routes.remove(path)!=null) {
                        denied.put(path,"ambiguous handler");
                        continue;
                    }
                    try {
                        require(mapping.getParamsCondition().isEmpty() && mapping.getHeadersCondition().isEmpty()
                            && mapping.getProducesCondition().isEmpty() && mapping.getConsumesCondition().isEmpty(),
                            "conditional mapping");
                        routes.put(path,witness.resolve(path,method));
                    } catch (Exception ex) {
                        denied.put(path,ex instanceof UnsupportedOperationException ? ex.getMessage() : "cannot resolve "+method.getName()+": "+ex.getClass().getSimpleName());
                    }
                }
            }
            var tables = new TreeMap<String,String>();
            for (Class<?> domain : witness.repositories) {
                var descriptor = witness.factory.getMappingMetamodel().findEntityDescriptor(domain);
                if (descriptor instanceof AbstractEntityPersister entity)
                    tables.put(domain.getName(), entity.getTableName());
            }
            var dialect=witness.factory.getJdbcServices().getDialect();
            var facts=Map.of("libraries",libs,"dialect",dialect.getClass().getName(),
                "serverMajor",dialect.getVersion().getMajor(),"openInView",
                ctx.getEnvironment().getProperty("spring.jpa.open-in-view",Boolean.class,true),"profile",profile(ctx),"tables",tables,"sha256",HexFormat.of().formatHex(digest.digest()),"routes",routes,"denied",denied);
            Files.writeString(Path.of("mapping.json"),JsonProperties.encode(facts));
        }
    }
}
