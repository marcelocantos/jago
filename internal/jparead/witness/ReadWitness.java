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
        Handle reference, lambda;
        List<String> indy = new ArrayList<>(), bootstraps = new ArrayList<>();

        Body(Method method) throws IOException { this(method.getDeclaringClass(),key(method)); }
        Body(Class<?> c,String member) throws IOException {
            super(ASM9);
            try (var stream = c.getResourceAsStream("/" + owner(c) + ".class")) {
                new ClassReader(stream).accept(new ClassVisitor(ASM9) {
                    public MethodVisitor visitMethod(int access, String name, String desc, String sig, String[] errors) {
                        return (name + desc).equals(member) ? Body.this : null;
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
            indy.add(d);
            bootstraps.add(h.getOwner() + "." + h.getName());
            boolean meta = h.getOwner().equals("java/lang/invoke/LambdaMetafactory") && h.getName().equals("metafactory")
                && args.length == 3 && args[1] instanceof Handle;
            if (meta) lambda = (Handle)args[1];
            if (meta && lambda.getTag() == H_INVOKEVIRTUAL) reference = lambda;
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
    record Column(String property, String sql, String json,String type) {}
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
            ReadContract.scalar(entity.getIdentifierMapping(),id,Integer.class);
            cols.add(new Column(id,single(entity.getIdentifierColumnNames()),names.remove(id),Integer.class.getName()));
            for (String name : entity.getPropertyNames()) {
                var t = entity.getPropertyType(name);
                if (t.isCollectionType()) {
                    require(role==null && t.getReturnedClass()==Set.class, "only one set role supported");
                    role = name;
                    continue;
                }
                require(Set.of(String.class,Integer.class,Long.class,Boolean.class).contains(t.getReturnedClass()) && !t.isAssociationType(), "unsupported scalar "+name);
                ReadContract.scalar(entity.findAttributeMapping(name),name,t.getReturnedClass());
                cols.add(new Column(name,single(entity.getPropertyColumnNames(name)),names.remove(name),t.getReturnedClass().getName()));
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
    static Failure failure(Class<?> c) throws Exception {
        for (var m : c.getDeclaredMethods()) {
            var ex=m.getAnnotation(ExceptionHandler.class);
            var status=m.getAnnotation(ResponseStatus.class);
            if (ex==null || status==null || !Arrays.equals(ex.value(),new Class<?>[]{LazyInitializationException.class})) continue;
            ReadContract.annotations(m,ExceptionHandler.class,ResponseStatus.class);
            require(m.getParameterCount()==1 && m.getParameterTypes()[0]==LazyInitializationException.class &&
                ex.produces().length==0 && status.reason().isEmpty(),"unsupported @ExceptionHandler "+m);
            ReadContract.annotations(m.getParameters()[0]);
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

    // defaultValue: the annotation's defaultValue, or null without one.
    record Param(String name,String type,boolean required,boolean path,String defaultValue) {
        Param(String name,String type,boolean required,boolean path) { this(name,type,required,path,null); }
        static Param of(java.lang.reflect.Parameter p) {
            var query=AnnotatedElementUtils.findMergedAnnotation(p,RequestParam.class);
            var path=AnnotatedElementUtils.findMergedAnnotation(p,PathVariable.class);
            require((path==null)!=(query==null) && (query==null || query.defaultValue().equals(ValueConstants.DEFAULT_NONE))
                && (path==null || path.required()),"unsupported parameter");
            String name=path==null?query.value():path.value();
            if (name.isEmpty() && p.isNamePresent()) name=p.getName();
            require(!name.isEmpty(),"unresolved parameter name");
            return new Param(name,p.getType().getName(),path!=null || query.required(),path!=null);
        }
    }
    record Service(String className,String method,List<Integer> lookups,List<Integer> accesses,int missingStatus) {}

    // Accept only straight-line findById(...).orElseThrow() assignments,
    // followed by a sum of sizes of those locals' lazy sets. Both sequences
    // retain source order. Repeated arguments and repeated locals are legal.
    Service sequence(Class<?> controller,Method method, Body b, Model model, Relation rel) throws Exception {
        int n=b.fields.size(), arity=method.getParameterCount();
        require(rel!=null && rel.lazy && rel.batch==1 && n>=2 && arity>0 && method.getReturnType()==int.class
            && Arrays.stream(method.getParameterTypes()).allMatch(t->t==Integer.class)
            && b.types.equals(Collections.nCopies(n,owner(model.type))) && b.fields.stream().distinct().count()==1
            && b.calls.size()>2*n && b.calls.size()%2==0,"unsupported service sequence");
        var ops=new ArrayList<Integer>();
        var lookups=new ArrayList<Integer>();
        var accesses=new ArrayList<Integer>();
        for (int i=0;i<n;i++) {
            ops.addAll(List.of(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,INVOKEVIRTUAL,CHECKCAST,ASTORE));
            require(b.calls.get(2*i).equals(b.calls.get(0)) &&
                b.calls.get(2*i+1).equals(new Call("java/util/Optional","orElseThrow","()Ljava/lang/Object;")),
                "unsupported service lookup");
        }
        for (int i=2*n;i<b.calls.size();i+=2) {
            ops.addAll(List.of(ALOAD,INVOKEVIRTUAL,INVOKEINTERFACE));
            if (i>2*n) ops.add(IADD);
            model.source(b.calls.get(i));
            require(b.calls.get(i+1).equals(new Call("java/util/Set","size","()I")),"unsupported service projection");
        }
        ops.add(IRETURN);
        require(b.ops.equals(ops),"unsupported service body");
        for (int i=0;i<n;i++) {
            int arg=b.vars.get(3*i+1)-1;
            require(b.vars.get(3*i)==0 && arg>=0 && arg<arity && b.vars.get(3*i+2)==arity+1+i,
                "unsupported lookup local");
            lookups.add(arg);
        }
        for (int slot:b.vars.subList(3*n,b.vars.size())) {
            int index=slot-arity-1;
            require(index>=0 && index<n,"unexpected collection owner");
            accesses.add(index);
        }
        for (var m:controller.getDeclaredMethods()) {
            var handler=AnnotatedElementUtils.findMergedAnnotation(m,ExceptionHandler.class);
            var status=AnnotatedElementUtils.findMergedAnnotation(m,ResponseStatus.class);
            if (handler==null || status==null || !Arrays.equals(handler.value(),new Class<?>[]{NoSuchElementException.class})) continue;
            ReadContract.annotations(m,ExceptionHandler.class,ResponseStatus.class);
            require(controller.isAnnotationPresent(RestController.class) && handler.produces().length==0 &&
                status.reason().isEmpty() && status.code().is4xxClientError() && m.getParameterCount()==0
                && m.getReturnType()==void.class && new Body(m).is(RETURN),"unsupported missing row handler");
            return new Service(owner(method.getDeclaringClass()),key(method),lookups,accesses,status.code().value());
        }
        throw new UnsupportedOperationException("unmodelled missing row handler");
    }

    record XmlField(String name,String property,String getter,List<XmlField> children) {}
    record Xml(String root,XmlField items,boolean first) {}
    interface XmlMapper {
        Xml describe(ReadWitness witness,List<Class<?>> types,boolean first) throws Exception;
    }

    record Route(String path, String controller, String handler, String repository, String call,
        String kind, List<Param> params, Service service, String response, String predicate, String order, boolean descending,
        String wrapper, String wrapperType, String wrapperGetter, boolean jsonOnly, Xml xml, boolean size, boolean inside, Failure failure, String cache, ReadExtensions.Effects effects, Entity root, Relation relation, View errorView) {}

    static void readOnly(TransactionAttribute tx) {
        require(tx!=null && (tx.getQualifier()==null || tx.getQualifier().isEmpty())
            && (!(tx instanceof RuleBasedTransactionAttribute rules) || rules.getRollbackRules().isEmpty())
            && tx.isReadOnly() && tx.getPropagationBehavior()==TransactionAttribute.PROPAGATION_REQUIRED
            && tx.getIsolationLevel()==TransactionAttribute.ISOLATION_DEFAULT && tx.getTimeout()==TransactionAttribute.TIMEOUT_DEFAULT,
            "need read-only REQUIRED advice");
    }

    Xml responseWriter(Class<?> type,boolean jsonOnly,List<Class<?>> types) throws Exception {
        var adapter=ctx.getBean(org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.class);
        var jsonType=org.springframework.http.MediaType.APPLICATION_JSON;
        var media=List.of(jsonType,org.springframework.http.MediaType.valueOf("application/*+json"));
        Class<?> selected=null;
        boolean xml=false,xmlFirst=false;
        for (var converter:adapter.getMessageConverters()) {
            if (!converter.canWrite(type,jsonOnly?jsonType:null)) continue;
            var supported=converter.getSupportedMediaTypes(type);
            if (!jsonOnly && !types.isEmpty() && !xml && converter.getClass().getName().equals(
                    "org.springframework.http.converter.xml.Jaxb2RootElementHttpMessageConverter") &&
                    supported.stream().map(Object::toString).toList().equals(List.of("application/xml","text/xml","application/*+xml"))) {
                xmlFirst=selected==null;
                xml=true;
                continue;
            }
            // Boot 3 registers a second Jackson converter. MVC chooses
            // the first writer for each media type. A later converter
            // of the same class and media set cannot win this dispatch.
            if (selected==converter.getClass() && media.equals(supported)) continue;
            require(media.equals(supported) && json.writes(converter,type),
                "unsupported response writer "+converter.getClass().getSimpleName()+" for "+supported);
            selected=converter.getClass();
            if (jsonOnly) break;
        }
        require(selected!=null,"missing JSON response writer");
        if (!xml) return null;
        var mapper=(XmlMapper)Class.forName("XmlRead").getDeclaredConstructor().newInstance();
        return mapper.describe(this,types,xmlFirst);
    }

    // An expression over the model, for a view compiled symbolically (see
    // SymbolicView): op is var, prop, str, int, concat, text, date, add,
    // sub or a comparison.
    record Expr(String op,String value,List<Expr> args) {
        static Expr of(String op,String value,Expr... args) { return new Expr(op,value,List.of(args)); }
    }
    // A text, message or link part, a value (value names a form property;
    // expr, when set, is the value instead), or a block: each repeats body
    // for every element of expr bound to value, writing sep before every
    // element after the first; if writes body when expr holds. A link
    // whose address embeds values has them as body.
    record ViewPart(String kind,String value,String escape,Expr expr,List<ViewPart> body,String sep) {
        ViewPart(String kind,String value,String escape) { this(kind,value,escape,null,List.of(),""); }
        ViewPart(String kind,String value) { this(kind,value,""); }
    }
    // A view compiled symbolically carries samples: models of the loaded
    // graph and the output the app's own engine rendered for each, with
    // messages and links in canonical form. The runtime must reproduce
    // every one before it serves the route.
    record Sample(Map<String,Object> model,String output) {}
    // Escapes maps each measured table name to the characters it replaces.
    record View(int status,List<ViewPart> parts, Map<String,Map<String,String>> messages,Map<String,Map<String,String>> escapes,List<Sample> samples) {
        View(int status,List<ViewPart> parts, Map<String,Map<String,String>> messages,Map<String,Map<String,String>> escapes) { this(status,parts,messages,escapes,List.of()); }
        View(int status,List<ViewPart> parts, Map<String,Map<String,String>> messages) { this(status,parts,messages,Map.of()); }
    }
    interface ViewMapper {
        View compile(ReadExtensions extensions,Class<?> controller,String name,int status) throws Exception;
        // A view whose model factory loads an entity graph by a path variable.
        GraphRead.Graph graph(ReadWitness witness,ReadExtensions extensions,Class<?> controller,String path) throws Exception;
        View compile(ReadExtensions extensions,Class<?> controller,String name,GraphRead.Graph graph) throws Exception;
        // A view rendered from the whole loaded graph (SymbolicView).
        View symbolic(ReadExtensions extensions,String name,GraphRead.Graph graph) throws Exception;
        // A view over one page of a repository's findAll (PageView).
        View paged(ReadExtensions extensions,PageView.Plan plan,Entity root,Relation relation) throws Exception;
    }
    record ViewRoute(String path,String controller,String handler,String kind,ReadExtensions.Effects effects,View view,
        List<Param> params,GraphRead.Graph graph,Map<String,View> errorViews) {}

    static ViewMapper viewCompiler() throws Exception {
        try { return (ViewMapper)Class.forName("ViewCompiler").getDeclaredConstructor().newInstance(); }
        catch (ClassNotFoundException e) { throw new UnsupportedOperationException("unmeasured view engine"); }
    }

    Object resolve(String path, Method method, boolean jsonOnly) throws Exception {
        require(supportedSession, "need open-in-view off, no lazy loads outside transactions or second-level cache");
        Class<?> c = method.getDeclaringClass();
        if (!AnnotatedElementUtils.hasAnnotation(c,ResponseBody.class) &&
            !AnnotatedElementUtils.hasAnnotation(method,ResponseBody.class)) {
            var body=new Body(method);
            boolean throwsError=body.is(NEW,DUP,LDC,INVOKESPECIAL,ATHROW) && body.types.equals(List.of("java/lang/RuntimeException"))
                && body.calls.equals(List.of(new Call("java/lang/RuntimeException","<init>","(Ljava/lang/String;)V")));
            // A path variable can reach only a proven model factory.
            boolean variable=path.contains("{");
            if (method.getReturnType()==org.springframework.web.servlet.ModelAndView.class) {
                // The handler loads the model factory's entity a second time
                // and renders that one with the whole graph.
                require(!jsonOnly && variable,"model and view without a path variable");
                require(!ReadContract.receiver(ctx,c,method,false).transactional(),"transactional view");
                var extensions=new ReadExtensions(ctx);
                // The Integer path variable must convert through Spring's own
                // converter before the application's formatters count as unused.
                extensions.builtInConversion(Integer.class);
                var effects=extensions.resolve(true);
                require(!effects.locale().isEmpty(),"unresolved view locale");
                var compiler=viewCompiler();
                var graph=compiler.graph(this,extensions,c,path);
                String name=new GraphRead(this).reload(c,method,graph);
                extensions.account(c,key(method));
                graph=new GraphRead.Graph(graph.model(),graph.param(),graph.factory(),graph.repository(),graph.call(),graph.root(),true);
                var view=compiler.symbolic(extensions,name,graph);
                var errors=new TreeMap<String,View>();
                for (int status:List.of(400,500)) errors.put(Integer.toString(status),viewCompiler().compile(extensions,null,"error",status));
                responseWriter(LinkedHashMap.class,false,List.of());
                json.errorBody();
                ReadContract.controller(ctx,c,effects.roots());
                return new ViewRoute(path,owner(c),key(method),"graph",effects,view,
                    List.of(new Param(graph.param(),Integer.class.getName(),true,true)),graph,errors);
            }
            if (!jsonOnly && PageView.handles(method)) return PageView.resolve(this,path,c,method);
            require(!jsonOnly && method.getParameterCount()==0 && method.getReturnType()==String.class &&
                (body.is(LDC,ARETURN) || throwsError) && body.constants.getFirst() instanceof String && ReadExtensions.plain(c)
                && c.getInterfaces().length==0 && !(variable && throwsError),"view, not a response body: need a constant view name and empty model");
            require(!ReadContract.receiver(ctx,c,method,false).transactional(),"transactional view");
            var extensions=new ReadExtensions(ctx);
            // A path variable converts through the conversion service; prove
            // it selects Spring's own converter, not an application formatter.
            if (variable) extensions.builtInConversion(Integer.class);
            var effects=extensions.resolve(true);
            require(!effects.locale().isEmpty(),"unresolved view locale");
            if (throwsError) {
                require(c.getDeclaredMethods().length==1,"additional exception handling");
                responseWriter(LinkedHashMap.class,false,List.of());
                json.errorBody();
            }
            if (variable) {
                var compiler=viewCompiler();
                // The only argument is an Integer path variable, converted as
                // proven above.
                var graph=compiler.graph(this,extensions,c,path);
                var view=compiler.compile(extensions,c,(String)body.constants.getFirst(),graph);
                // Conversion failures and the missing row reach Boot's error page.
                var errors=new TreeMap<String,View>();
                for (int status:List.of(400,500)) errors.put(Integer.toString(status),viewCompiler().compile(extensions,null,"error",status));
                responseWriter(LinkedHashMap.class,false,List.of());
                json.errorBody();
                ReadContract.controller(ctx,c,effects.roots());
                // A path variable named in the matched pattern is always
                // present, so required=false on the factory changes nothing.
                return new ViewRoute(path,owner(c),key(method),"graph",effects,view,
                    List.of(new Param(graph.param(),Integer.class.getName(),true,true)),graph,errors);
            }
            var view=viewCompiler().compile(extensions,c,throwsError ? "error" : (String)body.constants.getFirst(),throwsError ? 500 : 0);
            ReadContract.controller(ctx,c,effects.roots());
            return new ViewRoute(path,owner(c),key(method),"view",effects,view,List.of(),null,Map.of());
        }
        Method endpoint=method;
        var receiver=ReadContract.receiver(ctx,c,endpoint,false);
        boolean inside=receiver.transactional();
        var b=new Body(endpoint);
        // Remove only an exact terminal ResponseEntity factory. The
        // remaining instructions must still prove direct delegation.
        String response="";
        if (endpoint.getReturnType()==org.springframework.http.ResponseEntity.class) {
            require(b.ops.size()>=2 && b.ops.get(b.ops.size()-2)==INVOKESTATIC && b.ops.getLast()==ARETURN,
                "unsupported ResponseEntity body");
            var factory=b.calls.removeLast();
            String type="org/springframework/http/ResponseEntity";
            if (factory.equals(new Call(type,"of","(Ljava/util/Optional;)L"+type+";"))) response="of";
            else if (factory.equals(new Call(type,"ok","(Ljava/lang/Object;)L"+type+";"))) response="ok";
            else throw new UnsupportedOperationException("unsupported ResponseEntity factory "+factory);
            b.ops.remove(b.ops.size()-2);
        }
        Service service=null;
        if (b.fields.size()==1 && b.ops.size()>=4 && b.ops.get(0)==ALOAD && b.ops.get(1)==GETFIELD
                && b.ops.contains(INVOKEVIRTUAL) && !b.ops.contains(INVOKEINTERFACE)) {
            var expected=new ArrayList<>(List.of(ALOAD,GETFIELD));
            var slots=new ArrayList<>(List.of(0));
            for (var t:endpoint.getParameterTypes()) {
                expected.add(t==int.class?ILOAD:ALOAD);
                slots.add(slots.size());
            }
            expected.add(INVOKEVIRTUAL);
            expected.add(endpoint.getReturnType()==int.class?IRETURN:ARETURN);
            require(b.ops.equals(expected) && b.vars.equals(slots),"unsupported controller body");
            var target=ReadContract.dependency(ctx,receiver,b.fields.get(0));
            var invoke=b.calls.get(0);
            method=invoke.resolve(target);
            require(invoke.owner.equals(owner(target)) && Arrays.equals(method.getParameterTypes(),endpoint.getParameterTypes())
                && (response.isEmpty()?method.getReturnType()==endpoint.getReturnType():
                    response.equals("of")?method.getReturnType()==Optional.class:method.getReturnType()==List.class),"unsupported service signature");
            receiver=ReadContract.receiver(ctx,target,method,true);
            inside|=receiver.transactional();
            service=new Service(owner(target),key(method),List.of(),List.of(),0);
            b=new Body(method);
        }
        boolean optional=response.equals("of");
        boolean multiple=service!=null && b.fields.size()>1;
        require(!multiple || inside,"multiple reads require a transaction");
        String wrapper="",wrapperType="",wrapperGetter="";
        boolean size=b.is(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,INVOKEVIRTUAL,CHECKCAST,INVOKEVIRTUAL,INVOKEINTERFACE,IRETURN);
        boolean one=b.is(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,ACONST_NULL,INVOKEVIRTUAL,CHECKCAST,ARETURN);
        boolean wrap=b.is(NEW,DUP,INVOKESPECIAL,ASTORE,ALOAD,INVOKEVIRTUAL,ALOAD,GETFIELD,INVOKEINTERFACE,INVOKEINTERFACE,POP,ALOAD,ARETURN);
        boolean page=b.is(ALOAD,GETFIELD,ILOAD,ILOAD,INVOKESTATIC,INVOKEINTERFACE,ARETURN);
        require(response.isEmpty() || !(multiple || size || one || page || wrap),"unsupported ResponseEntity projection");
        if (page) {
            require(b.vars.equals(List.of(0,1,2)) && Arrays.equals(method.getParameterTypes(),new Class<?>[]{int.class,int.class})
                && b.calls.get(0).equals(new Call("org/springframework/data/domain/PageRequest","of",
                    "(II)Lorg/springframework/data/domain/PageRequest;"))
                && method.getReturnType()==org.springframework.data.domain.Page.class,"unsupported PageRequest");
        } else if (wrap) {
            var result=method.getReturnType();
            ReadContract.invisible(result);
            ReadContract.annotations(result,jakarta.xml.bind.annotation.XmlRootElement.class);
            var ctor=new Body(result,"<init>()V");
            require(result.getSuperclass()==Object.class && result.getInterfaces().length==0 &&
                result.getDeclaredFields().length==1 && result.getDeclaredMethods().length==1 &&
                result.getDeclaredConstructors().length==1 && new Body(result,"<clinit>()V").ops.isEmpty() &&
                ctor.is(ALOAD,INVOKESPECIAL,RETURN) && ctor.calls("java/lang/Object.<init>"),
                "unsupported wrapper state or constructor");
            ReadContract.annotations(result.getDeclaredConstructor());
            var prop=getters(result);
            require(prop.size()==1 && b.types.equals(List.of(owner(result))) && b.vars.equals(List.of(1,1,0,1))
                && b.calls.get(0).equals(new Call(owner(result),"<init>","()V"))
                && b.calls.get(3).equals(new Call("java/util/List","addAll","(Ljava/util/Collection;)Z")), "unsupported result wrapper");
            wrapper=prop.keySet().iterator().next();
            var getter=prop.get(wrapper);
            require(b.calls.get(1).resolve(result).equals(getter),"different list property");
            ReadContract.annotations(getter,jakarta.xml.bind.annotation.XmlElement.class);
            var getterBody=new Body(getter);
            var field=result.getDeclaredField(getterBody.collection("java/util/ArrayList"));
            ReadContract.annotations(field);
            require(getter.getReturnType()==List.class && field.getType()==List.class &&
                !java.lang.reflect.Modifier.isStatic(field.getModifiers()) && !getterBody.jumps.isEmpty(),
                "wrapper must initialize an empty list");
            wrapperType=owner(result);
            wrapperGetter=key(getter);
        } else if (!multiple) {
            require((size || one || b.is(ALOAD,GETFIELD,INVOKEINTERFACE,ARETURN)
                || b.is(ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,ARETURN)) &&
                b.vars.equals(method.getParameterCount()==0 ? List.of(0) : List.of(0,1)), service==null?"unsupported controller body":"unsupported service body");
        }
        Call call=b.calls.get(wrap?2:page?1:0);
        Class<?> repo=ReadContract.dependency(ctx,receiver,b.fields.get(0));
        require(call.owner.equals(owner(repo)) && repo.isInterface() && ctx.getBeanNamesForType(repo).length==1,
            "ambiguous repository receiver");
        var info=repositories.getRepositoryInformation(repo).orElseThrow(
            () -> new UnsupportedOperationException("no Spring Data repository"));
        var target=info.getRepositoryBaseClass();
        var m=call.resolve(repo);
        require(!m.isDefault(), "default repository method");
        require(target==org.springframework.data.jpa.repository.support.SimpleJpaRepository.class
            && !info.isCustomMethod(m) && info.getIdType()==Integer.class
            && (page || multiple?m.getParameterCount()==1:method.getParameterCount()==m.getParameterCount()), "custom repository or unsupported signature");
        ReadContract.repository(repo,m);
        ReadContract.session(ctx,factory);
        var model=new Model(info.getDomainType());
        var entity=model.describe();
        var rel=model.relation();

        if (multiple) service=sequence(c,method,b,model,rel);
        var extensions=new ReadExtensions(ctx);
        String cache=cacheable(m,repo,inside,false,extensions);

        var advice=advice(repo,m,target);
        boolean declared=advice.declared(), derived=advice.derived(), transactional=advice.transactional(), cacheAdvice=advice.cache();
        require(transactional || inside,"missing repository transaction");
        require(cache.isEmpty() || cacheAdvice, "inactive cache advice");
        String kind, predicate="", order="";
        var params=new ArrayList<Param>();
        for (var p:endpoint.getParameters()) params.add(Param.of(p));
        boolean required=params.stream().allMatch(Param::required),descending=false;
        if (declared) {
            require(!optional && !page && !size && !one && !wrap && required && m.getReturnType()==List.class
                && info.isQueryMethod(m) && m.getParameterCount()==1 && m.getParameterTypes()[0]==String.class
                && method.getParameterTypes()[0]==String.class, "unsupported declared query signature");
            var read=DeclaredRead.resolve(factory,m,model.type);
            kind="jpql";
            predicate=read.predicate();
            order=read.order();
            descending=read.descending();
        } else if (page) {
            require(required && info.isBaseClassMethod(m) && key(m).equals("findAll(Lorg/springframework/data/domain/Pageable;)Lorg/springframework/data/domain/Page;")
                && (rel==null || rel.lazy) && !derived && !declared,"unsupported paginated findAll");
            require(ctx.getEnvironment().getProperty("spring.data.web.pageable.serialization-mode","direct").equalsIgnoreCase("direct"),
                "unsupported page serialization");
            json.directPages();
            kind="page";
        } else if (one || size || multiple || optional) {
            require(info.isBaseClassMethod(m) && key(m).equals("findById(Ljava/lang/Object;)Ljava/util/Optional;")
                && (multiple || optional || b.types.equals(List.of(owner(model.type)))) && method.getParameterTypes()[0]==Integer.class && required
                && (rel==null || rel.lazy), "unsupported identifier lookup or eager join");
            kind="id";
            if (size) {
                require(rel!=null && b.calls.get(1).equals(new Call("java/util/Optional","orElseThrow","()Ljava/lang/Object;"))
                    && b.calls.get(3).equals(new Call("java/util/Set","size","()I")), "unsupported lazy access");
                model.source(b.calls.get(2));
            } else if (!multiple && !optional) require(b.calls.get(1).equals(new Call("java/util/Optional","orElse","(Ljava/lang/Object;)Ljava/lang/Object;")),
                "unsupported Optional adaptation");
        } else {
            require(m.getReturnType()==List.class || m.getReturnType()==Collection.class,"unsupported result type");
            if (m.getName().equals("findAll") && m.getParameterCount()==0 && info.isBaseClassMethod(m)) {
                kind="all";
            } else {
                require(derived && info.isQueryMethod(m) && m.getParameterCount()==1 && m.getParameterTypes()[0]==method.getParameterTypes()[0],
                    "expected one matching scalar PartTree argument");
                var tree=new PartTree(m.getName(),model.type);
                var parts=tree.getParts().toList();
                require(!tree.isDistinct() && !tree.isCountProjection() && !tree.isExistsProjection() && !tree.isDelete()
                    && !tree.isLimiting() && parts.size()==1 && parts.get(0).getType()==Part.Type.SIMPLE_PROPERTY
                    && parts.get(0).shouldIgnoreCase()==Part.IgnoreCaseType.NEVER && tree.getSort().toList().size()<=1,
                    "unsupported derived predicate or sort");
                kind="derived";
                predicate=parts.get(0).getProperty().toDotPath();
                require(model.entity.getPropertyType(predicate).getReturnedClass()==m.getParameterTypes()[0],
                    "predicate argument does not match attribute");
                for (var sort:tree.getSort()) {
                    order=sort.getProperty();
                    descending=sort.isDescending();
                }
            }
        }
        Xml xml=null;
        if (wrap) {
            var types=new ArrayList<Class<?>>();
            types.add(method.getReturnType());
            types.add(model.type);
            if (rel!=null) types.add(Class.forName(rel.child.className.replace('/','.')));
            xml=responseWriter(method.getReturnType(),jsonOnly,types);
        } else {
            Class<?> payload=page?org.springframework.data.domain.PageImpl.class:
                size || multiple?Integer.class:kind.equals("id")?model.type:ArrayList.class;
            responseWriter(payload,jsonOnly,List.of());
        }
        ReadContract.controller(ctx,c,Set.of());
        // A write-time 406 is dispatched through Boot's error view.
        // HTML can thus be selected even for an otherwise JSON-only body.
        var effects=extensions.resolve(params.isEmpty());
        View errorView=null;
        if (ctx.getResource("classpath:/templates/error.html").exists()) {
            require(!effects.locale().isEmpty() && params.isEmpty(),"unsupported error view locale or binding");
            errorView=viewCompiler().compile(extensions,null,"error",406);
        }
        return new Route(path,owner(c),key(endpoint),owner(repo),call.name+call.descriptor,kind,params,service,response,
            predicate,order,descending,wrapper,wrapperType,wrapperGetter,jsonOnly,xml,size,inside,size && !inside?failure(c):null,cache,effects,entity,rel,errorView);
    }

    record Advice(boolean declared,boolean derived,boolean transactional,boolean cache) {}

    // Verify what the proxy actually selected. A parsed method name alone
    // would misclassify a named or annotated query as a derived one.
    // Cache advice must run outside the transaction.
    Advice advice(Class<?> repo,Method m,Class<?> target) throws Exception {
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
        return new Advice(declared,derived,transactional,cacheAdvice);
    }

    // The repository method's single @Cacheable under Spring's default
    // key, or "" without one. keyed: the method's one argument is the key
    // (SimpleKeyGenerator returns a single argument itself); otherwise it
    // takes none and the key is SimpleKey.EMPTY.
    String cacheable(Method m,Class<?> repo,boolean inside,boolean keyed,ReadExtensions extensions) throws Exception {
        var source=ctx.getBeanProvider(CacheOperationSource.class).getIfAvailable();
        var caches=source==null?null:source.getCacheOperations(m,repo);
        if (caches==null || caches.isEmpty()) return "";
        require(caches.size()==1 && caches.iterator().next() instanceof CacheableOperation
            && m.getParameterCount()==(keyed?1:0) && !inside,"unsupported cache advice");
        var op=(CacheableOperation)caches.iterator().next();
        require(op.getCacheNames().size()==1 && op.getKey().isEmpty() && op.getCondition().isEmpty()
            && op.getUnless().isEmpty() && !op.isSync() && op.getKeyGenerator().isEmpty()
            && op.getCacheManager().isEmpty() && op.getCacheResolver().isEmpty(),"nondefault cache key or provider");
        if (keyed) {
            var interceptors=ctx.getBeansOfType(CacheInterceptor.class).values();
            require(interceptors.size()==1 && interceptors.iterator().next().getKeyGenerator().getClass()==SimpleKeyGenerator.class,
                "nondefault cache key generator");
        }
        String cache=op.getCacheNames().iterator().next();
        extensions.cache(cache);
        return cache;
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
            var configuration=ReadContract.configuration(ctx,witness.factory);
            var routes=new TreeMap<String,Object>();
            var denied=new TreeMap<String,String>();
            // The write lane (internal/jpawrite) keys its routes by method and path.
            var writes=new TreeMap<String,Object>();
            var writeDenied=new TreeMap<String,String>();
            var writer=new WriteWitness(witness);
            for (var entry:mvc.getHandlerMethods().entrySet()) {
                var mapping=entry.getKey();
                var method=entry.getValue().getMethod();
                var verbs=mapping.getMethodsCondition().getMethods();
                if (verbs.size()==1 && !verbs.contains(RequestMethod.GET)) {
                    String verb=verbs.iterator().next().name();
                    for (var path:mapping.getPatternValues()) {
                        String key=verb+" "+path;
                        if (writeDenied.containsKey(key) || writes.remove(key)!=null) {
                            writeDenied.put(key,"ambiguous handler");
                            continue;
                        }
                        try {
                            require(mapping.getParamsCondition().isEmpty() && mapping.getHeadersCondition().isEmpty()
                                && mapping.getProducesCondition().isEmpty() && mapping.getConsumesCondition().isEmpty(),
                                "conditional mapping");
                            require(configuration.isEmpty(),configuration);
                            writes.put(key,writer.resolve(verb,path,method));
                        } catch (Exception ex) {
                            if (System.getenv("JAGO_WITNESS_DEBUG")!=null) ex.printStackTrace();
                            writeDenied.put(key,ex instanceof UnsupportedOperationException ? ex.getMessage() : "cannot resolve "+method.getName()+": "+ex.getClass().getSimpleName());
                        }
                    }
                    continue;
                }
                if (!mapping.getMethodsCondition().getMethods().equals(Set.of(RequestMethod.GET))) continue;
                for (var path:mapping.getPatternValues()) {
                    if (denied.containsKey(path) || routes.remove(path)!=null) {
                        denied.put(path,"ambiguous handler");
                        continue;
                    }
                    try {
                        var produces=mapping.getProducesCondition();
                        boolean jsonOnly=produces.getExpressions().size()==1 &&
                            produces.getProducibleMediaTypes().equals(Set.of(org.springframework.http.MediaType.APPLICATION_JSON));
                        require(mapping.getParamsCondition().isEmpty() && mapping.getHeadersCondition().isEmpty()
                            && (produces.isEmpty() || jsonOnly) && mapping.getConsumesCondition().isEmpty(),
                            "conditional mapping");
                        require(configuration.isEmpty(),configuration);
                        routes.put(path,witness.resolve(path,method,jsonOnly));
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
            var facts=new HashMap<String,Object>();
            facts.put("jsonEscapes",witness.json.escapes());
            // Message fallback ("*") and anything else locale-, zone- or
            // charset-sensitive was measured under these. A deployment JVM
            // with other defaults is not what the replay evidence covers.
            facts.put("jvmDefaults",Map.of("locale",Locale.getDefault().toLanguageTag(),
                "zone",java.time.ZoneId.systemDefault().getId(),"charset",java.nio.charset.Charset.defaultCharset().name()));
            facts.putAll(Map.of("schema",2,"libraries",libs,"dialect",dialect.getClass().getName(),
                "serverMajor",dialect.getVersion().getMajor(),"openInView",
                ctx.getEnvironment().getProperty("spring.jpa.open-in-view",Boolean.class,true),"profile",profile(ctx),"tables",tables,"sha256",HexFormat.of().formatHex(digest.digest()),"routes",routes,"denied",denied));
            facts.put("writes",writes);
            facts.put("writeDenied",writeDenied);
            Files.writeString(Path.of("mapping.json"),JsonProperties.encode(facts));
        }
    }
}
