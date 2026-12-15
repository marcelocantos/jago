// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed;

import jakarta.annotation.PostConstruct;
import java.lang.reflect.Proxy;
import org.springframework.aop.framework.ProxyFactory;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.InitializingBean;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.boot.ApplicationRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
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

    @Bean(initMethod = "start")
    Counter proxiedCounter() { return new Target(); }

    @Bean
    Counter factoryProxy() { return proxy(new Hidden()); }

    @Bean(initMethod = "init")
    PrivateInit privateInit() { return new PrivateInit(); }

    @Bean
    static BeanPostProcessor wrapCounter() {
        return new BeanPostProcessor() {
            @Override
            public Object postProcessAfterInitialization(Object bean, String name) {
                return bean instanceof Target target ? proxy(target) : bean;
            }
        };
    }

    @Bean
    ApplicationRunner checkLifecycle(@Qualifier("proxiedCounter") Counter counter,
            @Qualifier("factoryProxy") Counter factory, PrivateInit direct, DefaultListableBeanFactory beans) {
        return args -> {
            if (getClass() == LifecycleConfig.class || initialized != 1
                    || !Proxy.isProxyClass(counter.getClass()) || counter instanceof InitializingBean
                    || !Proxy.isProxyClass(factory.getClass()) || factory instanceof InitializingBean
                    || counter.calls() != 2 || factory.calls() != 0 || direct.n != 1) {
                throw new IllegalStateException("wrong proxy exposure or initialization count");
            }
            beans.registerDisposableBean("directDestroy", new Direct());
        };
    }
}
