package rev.seed;

import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;

public class ViaIface implements IfaceBFPP {
    @Override
    public void postProcessBeanFactory(ConfigurableListableBeanFactory beanFactory) {}
}
