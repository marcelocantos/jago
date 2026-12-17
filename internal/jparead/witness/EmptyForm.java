// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.*;
import java.util.*;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.servlet.support.RequestContext;
import org.thymeleaf.spring6.context.webmvc.SpringWebMvcThymeleafRequestContext;
import org.thymeleaf.spring6.naming.SpringContextVariableNames;
import static org.springframework.asm.Opcodes.*;

// A no-argument GET receives no form binding. A model factory may initialize
// a fresh bean when an optional path variable cannot exist on this route.
// Prove that branch and its initial values without calling application code.
record EmptyForm(String name,Set<String> fields,java.lang.reflect.Method factory) {
    static EmptyForm resolve(Class<?> controller,ReadExtensions extensions) throws Exception {
        if (controller.getDeclaredMethods().length==1 && controller.getDeclaredFields().length==0 &&
            new ReadWitness.Body(controller,"<init>()V").is(ALOAD,INVOKESPECIAL,RETURN)) return null;
        var ctor=controller.getDeclaredConstructors()[0];
        ReadContract.annotations(ctor);
        var init=new ReadWitness.Body(controller,"<init>"+org.springframework.asm.Type.getConstructorDescriptor(ctor));
        ReadWitness.require(init.is(ALOAD,INVOKESPECIAL,ALOAD,ALOAD,PUTFIELD,RETURN)
            && init.vars.equals(List.of(0,0,1)) && init.calls("java/lang/Object.<init>") && ctor.getParameterCount()==1
            && org.springframework.data.repository.Repository.class.isAssignableFrom(ctor.getParameterTypes()[0]),
            "unsupported form controller constructor");
        for (var field:controller.getDeclaredFields()) {
            ReadContract.annotations(field);
            ReadWitness.require(field.getName().equals(init.fields.getFirst().name()) ||
                (Modifier.isStatic(field.getModifiers()) && Modifier.isFinal(field.getModifiers()) && field.getType()==String.class),
                "additional form controller state");
        }
        EmptyForm result=null;
        for (var m:controller.getDeclaredMethods()) {
            if (m.isSynthetic()) continue;
            if (m.isAnnotationPresent(InitBinder.class)) {
                ReadContract.annotations(m,InitBinder.class);
                var b=new ReadWitness.Body(m);
                int count=b.constants.size();
                var ops=new ArrayList<>(List.of(ALOAD,ICONST_0+count,ANEWARRAY));
                for (int i=0;i<count;i++) Collections.addAll(ops,DUP,ICONST_0+i,LDC,AASTORE);
                Collections.addAll(ops,INVOKEVIRTUAL,RETURN);
                ReadWitness.require(count>=1 && count<=5 && b.ops.equals(ops) && b.vars.equals(List.of(1))
                    && b.types.equals(List.of("java/lang/String")) && b.constants.stream().allMatch(String.class::isInstance)
                    && b.calls.equals(List.of(new ReadWitness.Call("org/springframework/web/bind/WebDataBinder","setAllowedFields","([Ljava/lang/String;)V")))
                    && Arrays.equals(m.getParameterTypes(),new Class<?>[]{org.springframework.web.bind.WebDataBinder.class}),
                    "unsupported form binder");
                extensions.account(controller,ReadWitness.key(m));
            } else if (m.isAnnotationPresent(ModelAttribute.class)) {
                ReadContract.annotations(m,ModelAttribute.class);
                var model=org.springframework.core.annotation.AnnotatedElementUtils.findMergedAnnotation(m,ModelAttribute.class);
                ReadWitness.require(result==null && !model.name().isBlank() && model.binding() && m.getParameterCount()==1
                    && m.getParameterTypes()[0]==Integer.class && !Modifier.isStatic(m.getModifiers()),"unsupported form model factory");
                var parameter=m.getParameters()[0];
                ReadContract.annotations(parameter,PathVariable.class);
                var pv=parameter.getAnnotation(PathVariable.class);
                var b=new ReadWitness.Body(m);
                String type=ReadWitness.owner(m.getReturnType());
                ReadWitness.require(pv!=null && !pv.required() &&
                    b.is(ALOAD,IFNONNULL,NEW,DUP,INVOKESPECIAL,GOTO,ALOAD,GETFIELD,ALOAD,INVOKEINTERFACE,ALOAD,INVOKEDYNAMIC,INVOKEVIRTUAL,CHECKCAST,ARETURN)
                    && b.vars.getFirst()==1 && b.labels.get(b.jumps.getFirst())==6 && b.labels.get(b.jumps.getLast())==14
                    && b.types.getFirst().equals(type) && b.calls.getFirst().equals(new ReadWitness.Call(type,"<init>","()V")),
                    "expected a new form for an absent path variable");
                result=new EmptyForm(model.name(),properties(m.getReturnType()),m);
                extensions.account(controller,ReadWitness.key(m));
            } else ReadContract.annotations(m,GetMapping.class,PostMapping.class);
        }
        ReadWitness.require(result!=null,"no supported initial model");
        return result;
    }

    static Set<String> properties(Class<?> bean) throws Exception {
        var fields=new TreeSet<String>();
        for (Class<?> c=bean;c!=Object.class;c=c.getSuperclass()) {
            ReadContract.invisible(c);
            ReadContract.annotations(c,jakarta.persistence.Entity.class,jakarta.persistence.Table.class,jakarta.persistence.MappedSuperclass.class);
            var b=new ReadWitness.Body(c,"<init>()V");
            var parent=ReadWitness.owner(c.getSuperclass())+".<init>";
            ReadWitness.require(new ReadWitness.Body(c,"<clinit>()V").ops.isEmpty() &&
                ((b.is(ALOAD,INVOKESPECIAL,RETURN) && b.calls(parent)) ||
                (b.is(ALOAD,INVOKESPECIAL,ALOAD,NEW,DUP,INVOKESPECIAL,PUTFIELD,RETURN) && b.calls(parent,"java/util/ArrayList.<init>")
                    && b.types.equals(List.of("java/util/ArrayList")) && b.fields.getFirst().descriptor().equals("Ljava/util/List;"))),
                "non-empty form constructor");
            for (var f:c.getDeclaredFields()) {
                ReadContract.annotations(f,jakarta.persistence.Id.class,jakarta.persistence.GeneratedValue.class,jakarta.persistence.Column.class,
                    jakarta.validation.constraints.NotBlank.class,jakarta.validation.constraints.Pattern.class,jakarta.validation.constraints.Size.class,
                    jakarta.persistence.OneToMany.class,jakarta.persistence.JoinColumn.class,jakarta.persistence.OrderBy.class);
                if (f.getType()!=String.class) continue;
                var name=f.getName();
                var getter=bean.getMethod("get"+Character.toUpperCase(name.charAt(0))+name.substring(1));
                ReadContract.annotations(getter);
                var g=new ReadWitness.Body(getter);
                ReadWitness.require(g.is(ALOAD,GETFIELD,ARETURN) && g.vars.equals(List.of(0)) &&
                    g.fields.equals(List.of(new ReadWitness.Call(ReadWitness.owner(c),name,"Ljava/lang/String;"))) && fields.add(name),
                    "computed or hidden form property "+name);
            }
        }
        var flag=bean.getMethod("isNew");
        ReadContract.annotations(flag);
        var b=new ReadWitness.Body(flag);
        ReadWitness.require(b.is(ALOAD,GETFIELD,IFNONNULL,ICONST_1,GOTO,ICONST_0,IRETURN) &&
            b.labels.get(b.jumps.getFirst())==5 && b.labels.get(b.jumps.getLast())==6 &&
            flag.getDeclaringClass().getDeclaredField(b.fields.getFirst().name()).isAnnotationPresent(jakarta.persistence.Id.class),
            "unproven new entity flag");
        return fields;
    }

    // BindStatus and the Spring dialect see an empty binding result. Neither
    // the request nor any form values are sampled from a running endpoint.
    Map<String,Object> model(org.springframework.context.ApplicationContext ctx) {
        Map<String,Object> values=new TreeMap<>();
        for (String f:fields) values.put(f,null);
        return model(ctx,values,true);
    }

    // A loaded entity has a non-null identifier. Its form values are the
    // caller's symbolic or sample strings for the same String properties.
    Map<String,Object> model(org.springframework.context.ApplicationContext ctx,Map<String,Object> values,boolean isNew) {
        ReadWitness.require(!ctx.containsBean("requestDataValueProcessor"),"custom form processor");
        var request=(HttpServletRequest)Proxy.newProxyInstance(getClass().getClassLoader(),new Class<?>[]{HttpServletRequest.class},
            (proxy,m,args)->switch(m.getName()) {
                case "getAttribute" -> RequestContext.WEB_APPLICATION_CONTEXT_ATTRIBUTE.equals(args[0]) ? ctx : null;
                case "getServletContext" -> ((org.springframework.web.context.WebApplicationContext)ctx).getServletContext();
                case "getLocale" -> Locale.ROOT;
                default -> throw new UnsupportedOperationException("request-dependent form: "+m.getName());
            });
        ReadWitness.require(values.keySet().equals(fields),"form values differ from the form properties");
        values=new TreeMap<>(values);
        values.put("new",isNew);
        var binding=new org.springframework.validation.MapBindingResult(values,name);
        var model=binding.getModel();
        model.put(SpringContextVariableNames.THYMELEAF_REQUEST_CONTEXT,
            new SpringWebMvcThymeleafRequestContext(new RequestContext(request,model),request));
        return model;
    }
}
