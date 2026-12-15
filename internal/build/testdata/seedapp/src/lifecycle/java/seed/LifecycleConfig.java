// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed;

import jakarta.annotation.PostConstruct;
import java.lang.reflect.Proxy;
import org.springframework.aop.framework.ProxyFactory;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.InitializingBean;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.boot.ApplicationRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration(proxyBeanMethods = false)
public class LifecycleConfig {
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

    public static final class PrivateInit {
        private int n;
        @PostConstruct private void init() { n++; }
    }

    public static final class Direct implements DisposableBean {
        public void destroy() {}
    }

    @Bean(initMethod = "start")
    Counter proxiedCounter() { return new Target(); }

    @Bean(initMethod = "init")
    PrivateInit privateInit() { return new PrivateInit(); }

    @Bean
    static BeanPostProcessor wrapCounter() {
        return new BeanPostProcessor() {
            @Override
            public Object postProcessAfterInitialization(Object bean, String name) {
                if (!(bean instanceof Target)) return bean;
                ProxyFactory factory = new ProxyFactory();
                factory.setTarget(bean);
                factory.setInterfaces(Counter.class);
                factory.setProxyTargetClass(false);
                return factory.getProxy();
            }
        };
    }

    @Bean
    ApplicationRunner checkLifecycle(Counter counter, PrivateInit direct, DefaultListableBeanFactory beans) {
        return args -> {
            if (!Proxy.isProxyClass(counter.getClass()) || counter instanceof InitializingBean
                    || counter.calls() != 2 || direct.n != 1) {
                throw new IllegalStateException("wrong proxy exposure or initialization count");
            }
            beans.registerDisposableBean("directDestroy", new Direct());
        };
    }
}
