package audit.ordinary;

import com.fasterxml.jackson.core.JsonGenerator;
import com.fasterxml.jackson.databind.*;
import java.io.IOException;
import org.springframework.aop.support.AopUtils;
import org.springframework.boot.jackson.*;
import org.springframework.context.annotation.*;
import org.springframework.dao.annotation.PersistenceExceptionTranslationPostProcessor;
import org.springframework.stereotype.*;
import org.springframework.web.context.annotation.RequestScope;

@Configuration(proxyBeanMethods=false)
@ComponentScan
public class OrdinaryBoot {
    @Bean static PersistenceExceptionTranslationPostProcessor translate() {return new PersistenceExceptionTranslationPostProcessor();}
    @Bean JsonComponentModule module() { return new JsonComponentModule(); }
    public static void main(String[] args) throws Exception {
        try(var ctx=new AnnotationConfigApplicationContext(OrdinaryBoot.class)) {
            var store=ctx.getBean(Store.class); System.out.println("REPO_PROXY "+AopUtils.isAopProxy(store)+" "+((org.springframework.aop.framework.Advised)store).getAdvisors()[0].getAdvice().getClass().getName()+" "+store.read());
            System.out.println("SCOPED "+ctx.getBeanFactory().getBeanDefinition("scopedTarget.ticket").getScope());
            System.out.println("JSON "+new ObjectMapper().registerModule(ctx.getBean(JsonComponentModule.class)).writeValueAsString(new Token()));
        }
    }
}
@Repository class Store { public String read() {return "read";} }
@Component @RequestScope class Ticket { public String id() {return "ticket";} }
class Token {}
@JsonComponent class Codec {
    public static class Encoder extends JsonSerializer<Token> {
        public void serialize(Token t,JsonGenerator g,SerializerProvider p) throws IOException {g.writeString("custom");}
    }
}
