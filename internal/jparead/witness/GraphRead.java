// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.*;
import java.util.*;
import jakarta.persistence.*;
import org.hibernate.engine.FetchStyle;
import org.hibernate.engine.FetchTiming;
import org.hibernate.metamodel.mapping.ForeignKeyDescriptor;
import org.hibernate.metamodel.mapping.internal.ToOneAttributeMapping;
import org.hibernate.persister.collection.AbstractCollectionPersister;
import org.hibernate.persister.entity.AbstractEntityPersister;
import org.springframework.cache.interceptor.CacheOperationSource;
import org.springframework.data.jpa.repository.support.SimpleJpaRepository;
import org.springframework.transaction.interceptor.TransactionInterceptor;
import org.springframework.web.bind.annotation.*;
import static org.springframework.asm.Opcodes.*;

// Hibernate 7.4's identifier loader for an eager entity graph, reached
// from an MVC model factory. The root joins its single eager one-to-many
// list and that element's optional eager many-to-one leaves. Each
// element's own eager one-to-many set follows in batched selects. Any
// other fetch shape, mapping feature or factory body stays on the JVM.
final class GraphRead {
    record Attr(String property,String column,String type,Node join) {}
    record Plural(String property,String key,String order,int batch,Node element) {}
    record Node(String className,String table,String alias,String id,List<Attr> attrs,Plural plural) {}
    // The model attribute is the entity found by the repository call. A
    // missing row throws the factory's IllegalArgumentException, which
    // no resolver maps: Boot renders status 500.
    record Graph(String model,String param,String factory,String repository,String call,Node root) {}

    static final Set<Class<?>> SCALARS=Set.of(String.class,Integer.class,java.time.LocalDate.class);

    final ReadWitness w;
    GraphRead(ReadWitness w) { this.w=w; }

    static void annotations(Class<?> type) throws Exception {
        for (var c=type;c!=Object.class;c=c.getSuperclass()) {
            ReadContract.invisible(c);
            ReadContract.annotations(c,Entity.class,Table.class,MappedSuperclass.class);
            for (var f:c.getDeclaredFields()) ReadContract.annotations(f,Id.class,GeneratedValue.class,Column.class,
                OneToMany.class,ManyToOne.class,JoinColumn.class,OrderBy.class,
                jakarta.validation.constraints.NotBlank.class,jakarta.validation.constraints.Size.class,
                jakarta.validation.constraints.Pattern.class,org.springframework.format.annotation.DateTimeFormat.class);
            for (var m:c.getDeclaredMethods()) ReadContract.annotations(m);
            for (var ctor:c.getDeclaredConstructors()) ReadContract.annotations(ctor);
        }
    }

    static Field field(Class<?> type,String name) {
        for (var c=type;c!=Object.class;c=c.getSuperclass()) {
            try { return c.getDeclaredField(name); } catch (NoSuchFieldException e) { /* inherited */ }
        }
        throw new UnsupportedOperationException("unmapped field "+name);
    }

    // depth 0 is the root, 1 a joined list element, 2 a batched set
    // element and 3 a joined many-to-one target. Only 0 and 1 may own a
    // collection and only 1 may own a many-to-one.
    // Hibernate names a joined or batched table after the attribute that
    // reaches it. Only the root uses its entity's alias stem.
    Node node(Class<?> type,int depth,String alias) throws Exception {
        var factory=w.factory;
        var entity=(AbstractEntityPersister)factory.getMappingMetamodel().getEntityDescriptor(type);
        annotations(type);
        ReadWitness.require(entity.getIdentifierType().getReturnedClass()==Integer.class && !entity.isInherited()
            && !entity.hasSubclasses() && !entity.hasFormulaProperties() && !entity.hasWhereRestrictions()
            && entity.getTableNames().length==1 && !entity.isVersioned() && entity.getMappedClass()==type,
            "need a single unfiltered table and Integer id on "+type.getName());
        var callbacks=factory.getEventEngine().getCallbackRegistry();
        for (var kind:org.hibernate.jpa.event.spi.CallbackType.values())
            ReadWitness.require(!callbacks.hasRegisteredCallbacks(type,kind),"unsupported callback "+kind+" on "+type.getName());
        String id=entity.getIdentifierPropertyName();
        ReadContract.scalar(entity.getIdentifierMapping(),id,Integer.class);
        var attrs=new ArrayList<Attr>();
        Plural plural=null;
        for (String name:entity.getPropertyNames()) {
            var mapping=entity.findAttributeMapping(name);
            var t=entity.getPropertyType(name);
            var options=mapping.getMappedFetchOptions();
            if (t.isCollectionType()) {
                var persister=(AbstractCollectionPersister)factory.getMappingMetamodel()
                    .getCollectionDescriptor(entity.getEntityName()+"."+name);
                Class<?> expected=depth==0?List.class:Set.class;
                ReadWitness.require(plural==null && depth<2,"nested or second collection "+name);
                ReadWitness.require(persister.isOneToMany() && !persister.isInverse() && !persister.hasIndex()
                    && !persister.hasWhereRestrictions() && persister.hasOrdering() && persister.getKeyColumnNames().length==1,
                    "unsupported collection mapping "+name);
                ReadWitness.require(!persister.isLazy() && options.getTiming()==FetchTiming.IMMEDIATE,"lazy collection "+name);
                // An unindexed List is a bag. The joined root list keeps row order; the batched set is a LinkedHashSet.
                ReadWitness.require(field(type,name).getType()==expected
                    && t.getClass()==(depth==0?org.hibernate.type.BagType.class:org.hibernate.type.OrderedSetType.class),
                    "unsupported collection type "+name+" "+t.getReturnedClass().getName());
                var element=persister.getElementPersister().getMappedClass();
                var child=node(element,depth+1,persister.getAttributeMapping().getSqlAliasStem());
                var order=field(type,name).getAnnotation(OrderBy.class);
                ReadWitness.require(order!=null && order.value().matches("\\w+( ASC)?"),"unsupported collection order "+name);
                String sort=order.value().split(" ")[0], column="";
                for (var a:child.attrs()) if (a.property().equals(sort) && a.join()==null) column=a.column();
                ReadWitness.require(!column.isEmpty(),"unmapped collection order "+name);
                plural=new Plural(name,persister.getKeyColumnNames()[0],column,Math.max(1,persister.getBatchSize()),child);
            } else if (t.isEntityType()) {
                ReadWitness.require(depth==1 && mapping instanceof ToOneAttributeMapping,"unsupported association "+name);
                var one=(ToOneAttributeMapping)mapping;
                ReadWitness.require(one.getCardinality()==ToOneAttributeMapping.Cardinality.MANY_TO_ONE
                    && one.getSideNature()==ForeignKeyDescriptor.Nature.KEY && one.isNullable() && !one.hasNotFoundAction()
                    && options.getTiming()==FetchTiming.IMMEDIATE && options.getStyle()==FetchStyle.JOIN,
                    "unsupported many-to-one "+name);
                var target=node(t.getReturnedClass(),3,one.getSqlAliasStem());
                var key=one.getForeignKeyDescriptor();
                ReadWitness.require(target.plural()==null && target.attrs().stream().allMatch(a->a.join()==null)
                    && key.getTargetPart() instanceof org.hibernate.metamodel.mapping.BasicEntityIdentifierMapping,
                    "unsupported many-to-one target "+name);
                attrs.add(new Attr(name,ReadWitness.single(entity.getPropertyColumnNames(name)),t.getReturnedClass().getName(),target));
            } else {
                ReadWitness.require(SCALARS.contains(t.getReturnedClass()) && !t.isAssociationType(),"unsupported scalar "+name);
                ReadContract.scalar(mapping,name,t.getReturnedClass());
                attrs.add(new Attr(name,ReadWitness.single(entity.getPropertyColumnNames(name)),t.getReturnedClass().getName(),null));
            }
        }
        ReadWitness.require(depth!=2 || attrs.stream().allMatch(a->a.join()==null),"association on a batched element");
        return new Node(ReadWitness.owner(type),entity.getRootTableName(),alias,
            ReadWitness.single(entity.getIdentifierColumnNames()),attrs,plural);
    }

    // The factory must be the absent/present ternary that EmptyForm admits.
    // Prove the present branch: the controller's repository field, the
    // inherited identifier loader under read-only advice, and a supplier
    // that only builds an IllegalArgumentException.
    Graph lookup(Class<?> controller,Method factory,String model,String path) throws Exception {
        var ctx=w.ctx;
        var b=new ReadWitness.Body(factory);
        var parameter=factory.getParameters()[0];
        var pv=parameter.getAnnotation(PathVariable.class);
        String param=pv.name().isEmpty()?pv.value():pv.name();
        ReadWitness.require(!param.isEmpty() && path.contains("{"+param+"}") && path.indexOf('{')==path.lastIndexOf('{'),
            "unsupported lookup path variable");
        var entity=factory.getReturnType();
        var repoField=b.fields.getFirst();
        var field=controller.getDeclaredField(repoField.name());
        var repo=field.getType();
        field.setAccessible(true);
        ReadWitness.require(repoField.owner().equals(ReadWitness.owner(controller)) && repo.isInterface()
            && ctx.getBeanNamesForType(repo).length==1 && ctx.getBean(controller).getClass()==controller
            && field.get(ctx.getBean(controller))==ctx.getBean(repo),"unresolved lookup repository");
        var call=b.calls.get(1);
        ReadWitness.require(b.calls.size()==3 && call.owner().equals(ReadWitness.owner(repo)) && call.name().equals("findById")
            && b.calls.get(2).equals(new ReadWitness.Call("java/util/Optional","orElseThrow","(Ljava/util/function/Supplier;)Ljava/lang/Object;"))
            && b.types.getLast().equals(ReadWitness.owner(entity)) && b.vars.equals(List.of(1,0,1,1)),
            "unsupported model lookup");
        // The supplier captures only the identifier and constructs the exception.
        ReadWitness.require(b.lambda!=null && b.lambda.getTag()==H_INVOKESTATIC && b.lambda.getOwner().equals(ReadWitness.owner(controller))
            && b.indy.getFirst().equals("(Ljava/lang/Integer;)Ljava/util/function/Supplier;"),"unsupported missing row supplier");
        var supplier=new ReadWitness.Body(controller,b.lambda.getName()+b.lambda.getDesc());
        ReadWitness.require(b.lambda.getDesc().equals("(Ljava/lang/Integer;)Ljava/lang/IllegalArgumentException;")
            && supplier.is(NEW,DUP,ALOAD,INVOKEDYNAMIC,INVOKESPECIAL,ARETURN) && supplier.vars.equals(List.of(0))
            && supplier.types.equals(List.of("java/lang/IllegalArgumentException"))
            && supplier.bootstraps.equals(List.of("java/lang/invoke/StringConcatFactory.makeConcatWithConstants"))
            && supplier.calls.equals(List.of(new ReadWitness.Call("java/lang/IllegalArgumentException","<init>","(Ljava/lang/String;)V"))),
            "unsupported missing row exception");

        var info=w.repositories.getRepositoryInformation(repo).orElseThrow(()->new UnsupportedOperationException("no Spring Data repository"));
        var m=call.resolve(repo);
        ReadWitness.require(info.getRepositoryBaseClass()==SimpleJpaRepository.class && !m.isDefault() && info.isBaseClassMethod(m)
            && !info.isCustomMethod(m) && info.getIdType()==Integer.class && info.getDomainType()==entity
            && info.getTargetClassMethod(m).equals(SimpleJpaRepository.class.getMethod("findById",Object.class))
            && m.getParameterCount()==1 && m.getParameterTypes()[0].isAssignableFrom(Integer.class)
            && parameter.getType()==Integer.class,"unsupported identifier lookup");
        ReadContract.repository(repo,m);
        ReadContract.session(ctx,w.factory);
        var source=ctx.getBeanProvider(CacheOperationSource.class).getIfAvailable();
        var caches=source==null?null:source.getCacheOperations(m,repo);
        ReadWitness.require(caches==null || caches.isEmpty(),"unsupported cache advice on lookup");
        boolean transactional=false;
        Object bean=ctx.getBean(repo);
        var seen=Collections.newSetFromMap(new IdentityHashMap<Object,Boolean>());
        while (bean instanceof org.springframework.aop.framework.Advised proxy && seen.add(bean)) {
            for (var advisor:proxy.getAdvisors()) {
                var advice=advisor.getAdvice();
                ReadContract.advisor(advice);
                ReadWitness.require(!(advice instanceof org.springframework.cache.interceptor.CacheInterceptor),"cache advice on lookup");
                if (advice instanceof TransactionInterceptor interceptor) {
                    var attr=interceptor.getTransactionAttributeSource().getTransactionAttribute(m,SimpleJpaRepository.class);
                    if (attr!=null) { ReadWitness.readOnly(attr); transactional=true; }
                }
                if (advice.getClass().getName().equals("org.springframework.data.repository.core.support.QueryExecutorMethodInterceptor")) {
                    var queries=advice.getClass().getDeclaredField("queries");
                    queries.setAccessible(true);
                    ReadWitness.require(((Map<?,?>)queries.get(advice)).get(m)==null,"query selected for identifier lookup");
                }
            }
            ReadWitness.require(proxy.getTargetSource().isStatic(),"dynamic repository target");
            bean=proxy.getTargetSource().getTarget();
        }
        ReadWitness.require(transactional && bean!=null && bean.getClass()==SimpleJpaRepository.class,"missing repository transaction");
        return new Graph(model,param,ReadWitness.key(factory),ReadWitness.owner(repo),call.name()+call.descriptor(),node(entity,0,((AbstractEntityPersister)w.factory.getMappingMetamodel().getEntityDescriptor(entity)).getSqlAliasStem()));
    }
}
