// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.*;
import java.util.*;
import org.springframework.context.ApplicationContext;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;
import org.springframework.web.servlet.i18n.LocaleChangeInterceptor;
import org.springframework.web.servlet.i18n.SessionLocaleResolver;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
import static org.springframework.asm.Opcodes.*;

// Recognize only the exact framework hooks replaced by the plan. All other
// cross-cutting roots remain in closure, including siblings on the same bean.
final class ReadExtensions {
    final ApplicationContext ctx;
    final SortedSet<String> roots=new TreeSet<>();
    String locale="";
    boolean caffeine;

    ReadExtensions(ApplicationContext ctx) { this.ctx=ctx; }

    record Effects(String locale, boolean caffeine, Set<String> roots) {}

    static Object field(Object target,String name) throws Exception {
        var f=target.getClass().getDeclaredField(name);
        f.setAccessible(true);
        return f.get(target);
    }

    void cache(String name) throws Exception {
        var manager=ctx.getBean(org.springframework.cache.CacheManager.class);
        if (manager.getClass()==org.springframework.cache.concurrent.ConcurrentMapCacheManager.class) return;
        ReadWitness.require(manager.getClass().getName().equals("org.springframework.cache.caffeine.CaffeineCacheManager"),
            "unsupported cache manager "+manager.getClass().getName());
        ReadWitness.require(field(manager,"cacheLoader")==null && Boolean.FALSE.equals(field(manager,"asyncCacheMode"))
            && ((Collection<?>)field(manager,"customCacheNames")).isEmpty(),"custom or asynchronous Caffeine cache");
        // Compare all builder state, not just expiration. Listeners, weak
        // references, statistics and schedulers also change semantics.
        var builder=field(manager,"cacheBuilder");
        var defaults=builder.getClass().getMethod("newBuilder").invoke(null);
        var differences=new TreeSet<String>();
        for (var f:builder.getClass().getDeclaredFields()) {
            if (Modifier.isStatic(f.getModifiers())) continue;
            f.setAccessible(true);
            if (!Objects.equals(f.get(builder),f.get(defaults))) differences.add(f.getName());
        }
        ReadWitness.require(differences.isEmpty(),"unsupported Caffeine option "+String.join(", ",differences));
        var cache=manager.getCache(name);
        ReadWitness.require(cache!=null && cache.getClass().getName().equals("org.springframework.cache.caffeine.CaffeineCache")
            && cache.getNativeCache().getClass().getName().equals("com.github.benmanes.caffeine.cache.UnboundedLocalCache$UnboundedLocalManualCache"),
            "need default unbounded manual Caffeine cache");
        caffeine=true;
    }

    void account(Class<?> type,String method) { roots.add(ReadWitness.owner(type)+"#"+method); }

    static boolean plain(Class<?> c) throws Exception {
        return c.getSuperclass()==Object.class && c.getDeclaredConstructors().length==1 &&
            new ReadWitness.Body(c,"<clinit>()V").ops.isEmpty();
    }

    static boolean simpleConfig(Class<?> c) throws Exception {
        var cfg=c.getDeclaredAnnotation(Configuration.class);
        return cfg!=null && !cfg.proxyBeanMethods() && plain(c) && c.getDeclaredFields().length==0 &&
            new ReadWitness.Body(c,"<init>()V").is(ALOAD,INVOKESPECIAL,RETURN);
    }

    // Boot consumes JCacheManagerCustomizer only when it creates a JCache
    // manager. Creation of the callback itself must be side-effect free.
    void unusedJCacheFactory(Class<?> c) throws Exception {
        if (!simpleConfig(c) || c.getInterfaces().length!=0 ||
            !c.isAnnotationPresent(org.springframework.cache.annotation.EnableCaching.class)) return;
        ReadContract.annotations(c,Configuration.class,org.springframework.cache.annotation.EnableCaching.class);
        for (var m:c.getDeclaredMethods()) {
            if (!m.isAnnotationPresent(Bean.class) || m.getParameterCount()!=0 ||
                !m.getReturnType().getName().equals("org.springframework.boot.cache.autoconfigure.JCacheManagerCustomizer")) continue;
            ReadContract.annotations(m,Bean.class);
            var b=new ReadWitness.Body(m);
            if (b.is(ALOAD,INVOKEDYNAMIC,ARETURN) && b.vars.equals(List.of(0)) && b.reference!=null &&
                    b.reference.getOwner().equals(ReadWitness.owner(c)) &&
                    b.reference.getDesc().equals("(Ljavax/cache/CacheManager;)V") &&
                    ctx.getBeanNamesForType(Class.forName("javax.cache.CacheManager")).length==0)
                account(c,ReadWitness.key(m));
        }
    }

    // With no handler arguments MVC invokes no Formatter. Check that
    // registering this concrete formatter only assigns its dependency.
    void unusedFormatter(Class<?> c) throws Exception {
        if (!Arrays.equals(c.getInterfaces(),new Class<?>[]{org.springframework.format.Formatter.class}) ||
            !plain(c) || c.getDeclaredFields().length!=1 || !c.isAnnotationPresent(org.springframework.stereotype.Component.class)) return;
        ReadContract.annotations(c,org.springframework.stereotype.Component.class);
        var f=c.getDeclaredFields()[0];
        ReadContract.annotations(f);
        var ctor=c.getDeclaredConstructors()[0];
        ReadContract.annotations(ctor);
        String init="<init>"+org.springframework.asm.Type.getConstructorDescriptor(ctor);
        var b=new ReadWitness.Body(c,init);
        if (!b.is(ALOAD,INVOKESPECIAL,ALOAD,ALOAD,PUTFIELD,RETURN) || !b.vars.equals(List.of(0,0,1)) ||
            !b.calls("java/lang/Object.<init>") || !b.fields.getFirst().name().equals(f.getName()) ||
            !Arrays.equals(ctor.getParameterTypes(),new Class<?>[]{f.getType()})) return;
        for (var m:c.getDeclaredMethods()) {
            if (!Set.of("print","parse").contains(m.getName())) return;
            ReadContract.annotations(m);
        }
        account(c,init);
        for (var m:c.getDeclaredMethods()) account(c,ReadWitness.key(m));
    }

    void localeConfig(Class<?> c,LocaleChangeInterceptor interceptor) throws Exception {
        if (!Arrays.equals(c.getInterfaces(),new Class<?>[]{WebMvcConfigurer.class}) ||
            !simpleConfig(c) || c.getDeclaredMethods().length!=2) return;
        var resolver=c.getDeclaredMethod("localeResolver");
        var add=c.getDeclaredMethod("addInterceptors",org.springframework.web.servlet.config.annotation.InterceptorRegistry.class);
        ReadContract.annotations(c,Configuration.class);
        ReadContract.annotations(resolver,Bean.class);
        ReadContract.annotations(add);
        var a=new ReadWitness.Body(resolver);
        var b=new ReadWitness.Body(add);
        String target=ReadWitness.owner(SessionLocaleResolver.class);
        String change=ReadWitness.owner(LocaleChangeInterceptor.class);
        ReadWitness.require(resolver.isAnnotationPresent(Bean.class) && ctx.getBean("localeResolver").getClass()==SessionLocaleResolver.class &&
            a.is(NEW,DUP,INVOKESPECIAL,ASTORE,ALOAD,GETSTATIC,INVOKEVIRTUAL,ALOAD,ARETURN) &&
            a.types.equals(List.of(target)) && a.vars.equals(List.of(1,1,1)) &&
            a.fields.equals(List.of(new ReadWitness.Call("java/util/Locale","ENGLISH","Ljava/util/Locale;"))) &&
            a.calls(target+".<init>",target+".setDefaultLocale") &&
            b.is(NEW,DUP,INVOKESPECIAL,ASTORE,ALOAD,LDC,INVOKEVIRTUAL,ALOAD,ALOAD,INVOKEVIRTUAL,POP,RETURN) &&
            b.types.equals(List.of(change)) && b.vars.equals(List.of(2,2,1,2)) &&
            b.calls(change+".<init>",change+".setParamName","org/springframework/web/servlet/config/annotation/InterceptorRegistry.addInterceptor") &&
            b.constants.equals(List.of(interceptor.getParamName())) && !interceptor.getParamName().isBlank() &&
            interceptor.getHttpMethods()==null && !interceptor.isIgnoreInvalidLocale() && locale.isEmpty(),
            "unsupported locale interceptor configuration");
        locale=interceptor.getParamName();
        account(c,"<init>()V");
        account(c,ReadWitness.key(resolver));
        account(c,ReadWitness.key(add));
    }

    // MVC binds a simple request parameter through the conversion service of
    // its binding initializer. Show that, for this target type, the service
    // selects one of Spring's own converters, so no application Formatter
    // runs and resolve(true) may account for them as constructed only.
    void builtInConversion(Class<?> target) throws Exception {
        var adapter=ctx.getBean(org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.class);
        var init=adapter.getWebBindingInitializer();
        ReadWitness.require(init!=null && init.getClass()==org.springframework.web.bind.support.ConfigurableWebBindingInitializer.class,
            "unsupported web binding initializer");
        var binding=(org.springframework.web.bind.support.ConfigurableWebBindingInitializer)init;
        var registrars=binding.getPropertyEditorRegistrars();
        ReadWitness.require(registrars==null || registrars.length==0,"property editor registrars");
        var service=binding.getConversionService();
        ReadWitness.require(service instanceof org.springframework.core.convert.support.GenericConversionService,"unsupported conversion service");
        var get=org.springframework.core.convert.support.GenericConversionService.class.getDeclaredMethod("getConverter",
            org.springframework.core.convert.TypeDescriptor.class,org.springframework.core.convert.TypeDescriptor.class);
        get.setAccessible(true);
        Object converter=get.invoke(service,org.springframework.core.convert.TypeDescriptor.valueOf(String.class),
            org.springframework.core.convert.TypeDescriptor.valueOf(target));
        // Converters and factories added through the registry are wrapped
        // in an adapter; look through it to the one that does the work.
        Object inner=null;
        if (converter!=null) for (String name:List.of("converterFactory","converter")) {
            try { inner=field(converter,name); break; } catch (NoSuchFieldException e) {}
        }
        ReadWitness.require(inner!=null && inner.getClass().getName().startsWith("org.springframework.core.convert.support."),
            "request parameter conversion to "+target.getName()+" through "+(inner==null ? converter : inner));
    }

    Effects resolve(boolean noArguments) throws Exception {
        var mvc=ctx.getBean("requestMappingHandlerMapping",RequestMappingHandlerMapping.class);
        for (var interceptor:mvc.getAdaptedInterceptors()) {
            if (interceptor.getClass()!=LocaleChangeInterceptor.class) continue;
            for (var config:ctx.getBeansOfType(WebMvcConfigurer.class).values()) {
                var c=config.getClass();
                if (!c.getName().startsWith("org.springframework.boot.") &&
                    !c.getName().startsWith("org.springframework.data.")) localeConfig(c,(LocaleChangeInterceptor)interceptor);
            }
            ReadWitness.require(!locale.isEmpty(),"unsupported locale change interceptor");
        }
        if (noArguments) for (var formatter:ctx.getBeansOfType(org.springframework.format.Formatter.class).values())
            unusedFormatter(formatter.getClass());
        var manager=ctx.getBeanProvider(org.springframework.cache.CacheManager.class).getIfUnique();
        if (manager!=null && manager.getClass().getName().equals("org.springframework.cache.caffeine.CaffeineCacheManager"))
            for (var c:ctx.getBeansWithAnnotation(org.springframework.cache.annotation.EnableCaching.class).values())
                unusedJCacheFactory(c.getClass());
        return new Effects(locale,caffeine,roots);
    }
}
