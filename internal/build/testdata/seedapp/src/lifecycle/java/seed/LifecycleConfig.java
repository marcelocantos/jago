// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed;

import jakarta.annotation.PostConstruct;
import java.lang.reflect.Proxy;
import org.springframework.aop.framework.AopProxyUtils;
import org.springframework.aop.framework.ProxyFactory;
import org.springframework.aop.support.AopUtils;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.InitializingBean;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.beans.factory.support.RootBeanDefinition;
import org.springframework.boot.ApplicationRunner;
import org.springframework.cache.annotation.Cacheable;
import org.springframework.cache.annotation.EnableCaching;
import org.springframework.cache.concurrent.ConcurrentMapCacheManager;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.Async;
import org.springframework.scheduling.annotation.EnableAsync;
import org.springframework.transaction.annotation.EnableTransactionManagement;
import org.springframework.transaction.annotation.Transactional;

@Configuration
@EnableTransactionManagement
@EnableAsync
@EnableCaching
public class LifecycleConfig implements InitializingBean {
    private int initialized;
    public void afterPropertiesSet() { initialized++; }

    public interface Counter {
        int calls();
    }

    public static final class Target implements Counter, InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
        public void start() {
            if (n != 1) throw new IllegalStateException("expected afterPropertiesSet first");
            n++;
        }
        public int calls() { return n; }
    }

    public static final class Hidden implements Counter, InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
        public int calls() { return n; }
    }

    // No target lifecycle contract. Only the post-processor's wrapper
    // exposes InitializingBean.
    public static final class Added implements Counter {
        public int calls() { return 0; }
    }

    public static class Exposed implements Counter, InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
        @Transactional public int calls() { return n; }
    }

    public static class Cg implements InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
        public void start() {
            if (n != 1) throw new IllegalStateException("missing interface init");
            n++;
        }
        @Cacheable("fixture") public int cached() { return n; }
    }

    public static class Worker implements InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
        @Async public void work() {}
    }

    public static class CgFactory implements InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
    }

    private static Counter proxy(Counter target) {
        ProxyFactory factory = new ProxyFactory();
        factory.setTarget(target);
        factory.setInterfaces(Counter.class);
        factory.setProxyTargetClass(false);
        return (Counter) factory.getProxy();
    }

    public static final class PrivateInit {
        private int n;
        @PostConstruct private void init() { n++; }
    }

    public static final class Direct implements DisposableBean {
        public void destroy() {}
    }

    public static final class Raw implements InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
    }

    public static final class Other implements InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
    }

    public static final class Early implements InitializingBean {
        private int n;
        public void afterPropertiesSet() { n++; }
    }

    public static final class Unseen implements InitializingBean {
        public void afterPropertiesSet() { throw new IllegalStateException("manual singleton initialized"); }
    }

    // Install before the witness's bean factory post-processor.
    public static final class EarlyInstaller implements ApplicationContextInitializer<ConfigurableApplicationContext> {
        public void initialize(ConfigurableApplicationContext context) {
            context.getBeanFactory().addBeanPostProcessor(new EarlySwap());
        }
    }

    public static final class EarlySwap implements BeanPostProcessor {
        @Override
        public Object postProcessAfterInitialization(Object bean, String name) {
            if (!"ahead".equals(name)) return bean;
            if (((Early) bean).n != 1) throw new IllegalStateException("original Early was not initialized");
            return new Early();
        }
    }

    @Bean Raw relay() { return new Raw(); }
    @Bean Early ahead() { return new Early(); }

    @Bean(initMethod = "start")
    Counter proxiedCounter() { return new Target(); }

    @Bean
    Counter factoryProxy() { return proxy(new Hidden()); }

    @Bean
    Counter addedInterface() { return new Added(); }

    @Bean
    Counter exposedProxy() { return new Exposed(); }

    @Bean
    ConcurrentMapCacheManager cacheManager() { return new ConcurrentMapCacheManager("fixture"); }

    @Bean(initMethod = "start")
    Cg cglibWrapped() { return new Cg(); }

    @Bean
    Worker asyncWorker() { return new Worker(); }

    @Bean
    CgFactory cglibFactory() {
        ProxyFactory factory = new ProxyFactory(new CgFactory());
        factory.setProxyTargetClass(true);
        return (CgFactory) factory.getProxy();
    }

    @Bean(initMethod = "init")
    PrivateInit privateInit() { return new PrivateInit(); }

    @Bean
    static BeanPostProcessor wrapCounter() {
        return new BeanPostProcessor() {
            @Override
            public Object postProcessBeforeInitialization(Object bean, String name) {
                return "relay".equals(name) ? new Other() : bean;
            }

            @Override
            public Object postProcessAfterInitialization(Object bean, String name) {
                if ("relay".equals(name)) {
                    if (((Other) bean).n != 1) throw new IllegalStateException("Other was not initialized");
                    return new Raw();
                }
                if (bean instanceof Added) {
                    ProxyFactory wrapper = new ProxyFactory(bean);
                    wrapper.addInterface(InitializingBean.class);
                    return wrapper.getProxy();
                }
                return bean instanceof Target target ? proxy(target) : bean;
            }
        };
    }

    @Bean
    ApplicationRunner checkLifecycle(@Qualifier("proxiedCounter") Counter counter,
            @Qualifier("factoryProxy") Counter factory, @Qualifier("addedInterface") Counter added,
            @Qualifier("exposedProxy") Counter exposed, Cg cached, Worker worker, CgFactory factoryClass,
            PrivateInit direct, DefaultListableBeanFactory beans) {
        return args -> {
            var processors = beans.getBeanPostProcessors();
            var types = processors.stream().map(p -> p.getClass().getName()).toList();
            int early = types.indexOf(EarlySwap.class.getName());
            int trace = types.indexOf("jago.witness.Lifecycle$InitTrace");
            int late = processors.indexOf(beans.getBean("wrapCounter"));
            if (early < 0 || (trace >= 0 && !(early < trace && trace < late))
                    || beans.getBean("ahead", Early.class).n != 0 || beans.getBean("relay", Raw.class).n != 0) {
                throw new IllegalStateException("wrong replacement or processor order " + types);
            }
            beans.registerBeanDefinition("unseen", new RootBeanDefinition(Unseen.class));
            beans.registerSingleton("unseen", new Unseen());
            if (getClass() == LifecycleConfig.class || initialized != 1
                    || !Proxy.isProxyClass(counter.getClass()) || counter instanceof InitializingBean
                    || !Proxy.isProxyClass(factory.getClass()) || factory instanceof InitializingBean
                    || counter.calls() != 2 || factory.calls() != 0 || direct.n != 1) {
                throw new IllegalStateException("wrong proxy exposure or initialization count");
            }
            if (!Proxy.isProxyClass(added.getClass()) || !(added instanceof InitializingBean)
                    || !(AopProxyUtils.getSingletonTarget(added) instanceof Added)) {
                throw new IllegalStateException("wrapper did not introduce InitializingBean");
            }
            if (!AopUtils.isJdkDynamicProxy(exposed) || !(exposed instanceof InitializingBean)
                    || ((Exposed) AopProxyUtils.getSingletonTarget(exposed)).n != 1) {
                throw new IllegalStateException("expected initialized transaction target and JDK proxy");
            }
            if (!AopUtils.isCglibProxy(cached) || ((Cg) AopProxyUtils.getSingletonTarget(cached)).n != 2) {
                throw new IllegalStateException("expected both init methods before cache proxy");
            }
            if (!AopUtils.isCglibProxy(worker) || ((Worker) AopProxyUtils.getSingletonTarget(worker)).n != 1) {
                throw new IllegalStateException("expected initialized async target");
            }
            if (!AopUtils.isCglibProxy(factoryClass)
                    || ((CgFactory) AopProxyUtils.getSingletonTarget(factoryClass)).n != 1) {
                throw new IllegalStateException("expected init via factory proxy");
            }
            beans.registerDisposableBean("directDestroy", new Direct());
        };
    }
}
