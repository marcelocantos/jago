// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.*;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.data.jpa.repository.support.SimpleJpaRepository;
import org.springframework.web.bind.annotation.RequestParam;
import static org.springframework.asm.Opcodes.*;

// A GET handler that renders one page of a repository's findAll as a view.
// A private method builds
// PageRequest.of(max(page, 1) - 1, size) and calls the repository. A page
// number below one or beyond the last page (at least one) redirects to a
// constant address with one constant query attribute; otherwise a second
// private method adds the page number, the total pages, the total elements
// and the content under four names and returns a constant view. Every
// other body stays on the JVM.
final class PageView {
    // dispatch: the method that calls the repository; model: the method
    // that fills the model. redirect: the redirect address and its query,
    // before the context path and session encoding.
    record Plan(String dispatch,String model,int size,String current,String total,String items,String list,
        String view,String redirect) {}
    record Route(String path,String controller,String handler,String repository,String call,String kind,
        List<ReadWitness.Param> params,String cache,ReadExtensions.Effects effects,ReadWitness.Entity root,
        ReadWitness.Relation relation,ReadWitness.View view,Map<String,ReadWitness.View> errorViews,Plan pageView) {}

    static final String PAGE="org/springframework/data/domain/Page";
    static final String MODEL="org/springframework/ui/Model";
    static final String REDIRECT="org/springframework/web/servlet/mvc/support/RedirectAttributes";
    static final String FIND_ALL="findAll(Lorg/springframework/data/domain/Pageable;)L"+PAGE+";";

    static boolean handles(Method m) {
        return m.getReturnType()==String.class && Arrays.equals(m.getParameterTypes(),new Class<?>[]{int.class,
            org.springframework.ui.Model.class,org.springframework.web.servlet.mvc.support.RedirectAttributes.class});
    }

    static Method own(Class<?> c,ReadWitness.Call call) throws Exception {
        for (var m:c.getDeclaredMethods()) if (ReadWitness.key(m).equals(call.name()+call.descriptor())) {
            ReadWitness.require(Modifier.isPrivate(m.getModifiers()) && !Modifier.isStatic(m.getModifiers()),"non-private page helper "+m.getName());
            ReadContract.annotations(m);
            return m;
        }
        throw new UnsupportedOperationException("unresolved page helper "+call.name());
    }

    static Route resolve(ReadWitness w,String path,Class<?> c,Method handler) throws Exception {
        var ctx=w.ctx;
        String self=ReadWitness.owner(c);
        var integer=new ReadWitness.Call("java/lang/Integer","valueOf","(I)Ljava/lang/Integer;");
        var b=new ReadWitness.Body(handler);
        ReadWitness.require(b.is(ALOAD,ILOAD,INVOKEVIRTUAL,ASTORE,ILOAD,ICONST_1,IF_ICMPLT,ILOAD,ALOAD,INVOKEINTERFACE,ICONST_1,INVOKESTATIC,IF_ICMPLE,
                ALOAD,LDC,ICONST_1,INVOKESTATIC,INVOKEINTERFACE,POP,LDC,ARETURN,ALOAD,ILOAD,ALOAD,ALOAD,INVOKEVIRTUAL,ARETURN)
            && b.vars.equals(List.of(0,1,4,1,1,4,3,0,1,4,2))
            && b.labels.get(b.jumps.get(0))==13 && b.labels.get(b.jumps.get(1))==21 && b.calls.size()==6
            && b.calls.get(0).owner().equals(self) && b.calls.get(0).descriptor().equals("(I)L"+PAGE+";")
            && b.calls.get(1).equals(new ReadWitness.Call(PAGE,"getTotalPages","()I"))
            && b.calls.get(2).equals(new ReadWitness.Call("java/lang/Math","max","(II)I"))
            && b.calls.get(3).equals(integer)
            && b.calls.get(4).equals(new ReadWitness.Call(REDIRECT,"addAttribute","(Ljava/lang/String;Ljava/lang/Object;)L"+REDIRECT+";"))
            && b.calls.get(5).owner().equals(self) && b.calls.get(5).descriptor().equals("(IL"+PAGE+";L"+MODEL+";)Ljava/lang/String;")
            && b.constants.size()==2 && b.constants.stream().allMatch(String.class::isInstance),
            "unsupported paged view handler");
        String attribute=(String)b.constants.get(0), redirect=(String)b.constants.get(1);
        // RedirectAttributes formats the Integer 1 as "1"; a word needs no
        // query encoding. The target has no URI template variables.
        ReadWitness.require(attribute.matches("\\w+") && redirect.matches("redirect:/[\\w./-]*") && !redirect.contains("..")
            && !redirect.contains("//"),"unsupported redirect "+redirect);

        var find=new ReadWitness.Body(c,b.calls.get(0).name()+b.calls.get(0).descriptor());
        own(c,b.calls.get(0));
        int size=find.ops.isEmpty() ? 0 : find.ops.get(0)-ICONST_0;
        ReadWitness.require(size>=1 && size<=5 && find.ops.subList(1,find.ops.size()).equals(List.of(ISTORE,ILOAD,ICONST_1,INVOKESTATIC,
                ISTORE,ILOAD,ICONST_1,ISUB,ILOAD,INVOKESTATIC,ASTORE,ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,ARETURN))
            && find.vars.equals(List.of(2,1,3,3,2,4,0,4)) && find.fields.size()==1 && find.fields.get(0).owner().equals(self)
            && find.calls.size()==3 && find.calls.get(0).equals(b.calls.get(2))
            && find.calls.get(1).equals(new ReadWitness.Call("org/springframework/data/domain/PageRequest","of",
                "(II)Lorg/springframework/data/domain/PageRequest;"))
            && (find.calls.get(2).name()+find.calls.get(2).descriptor()).equals(FIND_ALL),
            "unsupported page request");

        var fill=new ReadWitness.Body(c,b.calls.get(5).name()+b.calls.get(5).descriptor());
        own(c,b.calls.get(5));
        var add=new ReadWitness.Call(MODEL,"addAttribute","(Ljava/lang/String;Ljava/lang/Object;)L"+MODEL+";");
        ReadWitness.require(fill.is(ALOAD,INVOKEINTERFACE,ASTORE,
                ALOAD,LDC,ILOAD,INVOKESTATIC,INVOKEINTERFACE,POP,
                ALOAD,LDC,ALOAD,INVOKEINTERFACE,INVOKESTATIC,INVOKEINTERFACE,POP,
                ALOAD,LDC,ALOAD,INVOKEINTERFACE,INVOKESTATIC,INVOKEINTERFACE,POP,
                ALOAD,LDC,ALOAD,INVOKEINTERFACE,POP,LDC,ARETURN)
            && fill.vars.equals(List.of(2,4,3,1,3,2,3,2,3,4))
            && fill.calls.equals(List.of(new ReadWitness.Call(PAGE,"getContent","()Ljava/util/List;"),integer,add,
                new ReadWitness.Call(PAGE,"getTotalPages","()I"),integer,add,
                new ReadWitness.Call(PAGE,"getTotalElements","()J"),new ReadWitness.Call("java/lang/Long","valueOf","(J)Ljava/lang/Long;"),add,add))
            && fill.constants.size()==5 && fill.constants.stream().allMatch(String.class::isInstance),
            "unsupported page model");
        var names=fill.constants.subList(0,4).stream().map(String.class::cast).toList();
        String view=(String)fill.constants.get(4);
        ReadWitness.require(names.stream().allMatch(n->n.matches("[a-zA-Z]\\w*")) && new HashSet<>(names).size()==4
            && view.matches("[\\w/-]+"),"unsupported page model names");

        // The page number: an int request parameter with an integer default.
        var receiver=ReadContract.receiver(ctx,c,handler,false);
        ReadWitness.require(!receiver.transactional(),"transactional view");
        var p=handler.getParameters()[0];
        var query=AnnotatedElementUtils.findMergedAnnotation(p,RequestParam.class);
        ReadWitness.require(query!=null && handler.getParameters()[1].getAnnotations().length==0
            && handler.getParameters()[2].getAnnotations().length==0,"unsupported page parameters");
        String name=query.name().isEmpty() && p.isNamePresent() ? p.getName() : query.name();
        ReadWitness.require(name.matches("\\w+") && query.defaultValue().matches("-?[0-9]{1,9}"),"unsupported page parameter");

        var repo=ReadContract.dependency(ctx,receiver,find.fields.get(0));
        var call=find.calls.get(2);
        ReadWitness.require(repo.isInterface() && call.owner().equals(ReadWitness.owner(repo)) && ctx.getBeanNamesForType(repo).length==1,
            "ambiguous repository receiver");
        var info=w.repositories.getRepositoryInformation(repo).orElseThrow(()->new UnsupportedOperationException("no Spring Data repository"));
        var target=info.getRepositoryBaseClass();
        var m=call.resolve(repo);
        ReadWitness.require(!m.isDefault() && target==SimpleJpaRepository.class && !info.isCustomMethod(m) && info.isBaseClassMethod(m)
            && info.getIdType()==Integer.class,"custom repository or unsupported paginated findAll");
        ReadContract.repository(repo,m);
        ReadContract.session(ctx,w.factory);
        var model=w.new Model(info.getDomainType());
        var entity=model.describe();
        var rel=model.relation();
        // SpEL reads bean properties; the runtime holds Jackson's names.
        for (var col:entity.columns()) ReadWitness.require(col.property().equals(col.json()),"renamed property "+col.property());
        if (rel!=null) {
            ReadWitness.require(!rel.lazy(),"lazy collection in a view");
            for (var col:rel.child().columns()) ReadWitness.require(col.property().equals(col.json()),"renamed property "+col.property());
            for (var e:model.computed.entrySet()) {
                String getter=e.getValue().getName();
                ReadWitness.require(getter.equals("get"+Character.toUpperCase(e.getKey().charAt(0))+e.getKey().substring(1)),
                    "renamed property "+e.getKey());
            }
        }
        var extensions=new ReadExtensions(ctx);
        String cache=w.cacheable(m,repo,false,true,extensions);
        var advice=w.advice(repo,m,target);
        ReadWitness.require(advice.transactional() && !advice.declared() && !advice.derived(),"missing repository transaction");
        ReadWitness.require(cache.isEmpty() || advice.cache(),"inactive cache advice");
        // The only argument is an int request parameter; prove its converter
        // is Spring's before treating the application's formatters as unused.
        extensions.builtInConversion(int.class);
        var effects=extensions.resolve(true);
        ReadWitness.require(!effects.locale().isEmpty(),"unresolved view locale");

        var plan=new Plan(ReadWitness.key(own(c,b.calls.get(0))),ReadWitness.key(own(c,b.calls.get(5))),size,
            names.get(0),names.get(1),names.get(2),names.get(3),view,redirect.substring("redirect:".length())+"?"+attribute+"=1");
        var compiler=ReadWitness.viewCompiler();
        var page=compiler.paged(extensions,plan,entity,rel);
        var errors=new TreeMap<String,ReadWitness.View>();
        for (int status:List.of(400,500)) errors.put(Integer.toString(status),ReadWitness.viewCompiler().compile(extensions,null,"error",status));
        w.responseWriter(LinkedHashMap.class,false,List.of());
        w.json.errorBody();
        ReadContract.controller(ctx,c,effects.roots());
        var param=new ReadWitness.Param(name,"int",false,false,query.defaultValue());
        return new Route(path,self,ReadWitness.key(handler),ReadWitness.owner(repo),call.name()+call.descriptor(),"page",
            List.of(param),cache,effects,entity,rel,page,errors,plan);
    }
}
