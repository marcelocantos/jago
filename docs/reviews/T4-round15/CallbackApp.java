package review.web;

import org.springframework.beans.propertyeditors.CustomBooleanEditor;
import java.net.URI;
import java.net.http.*;
import org.springframework.boot.web.embedded.tomcat.TomcatServletWebServerFactory;
import org.springframework.boot.web.servlet.context.AnnotationConfigServletWebServerApplicationContext;
import org.springframework.boot.web.servlet.ServletRegistrationBean;
import org.springframework.context.annotation.*;
import org.springframework.stereotype.Controller;
import org.springframework.ui.Model;
import org.springframework.web.bind.WebDataBinder;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.servlet.DispatcherServlet;
import org.springframework.web.servlet.config.annotation.EnableWebMvc;

@Configuration(proxyBeanMethods=false) @EnableWebMvc
public class CallbackApp {
    @Bean TomcatServletWebServerFactory server() throws Exception {
        var f=new TomcatServletWebServerFactory(0);
        f.setAddress(java.net.InetAddress.getByName("127.0.0.1")); return f;
    }
    @Bean ServletRegistrationBean<DispatcherServlet> servlet(org.springframework.web.context.WebApplicationContext ctx) {
        return new ServletRegistrationBean<>(new DispatcherServlet(ctx), "/");
    }
    @Bean LocalController localController() { return new LocalController(); }
    public static void main(String[] args) throws Exception {
        try(var ctx=new AnnotationConfigServletWebServerApplicationContext(CallbackApp.class)) {
            var http=HttpClient.newHttpClient();
            for(String route:new String[]{"/ok?n=ten","/error-example"}) {
                var url=URI.create("http://127.0.0.1:"+ctx.getWebServer().getPort()+route);
                var res=http.send(HttpRequest.newBuilder(url).build(),HttpResponse.BodyHandlers.ofString());
                String expected=route.startsWith("/ok") ? "model true" : "handled";
                if(res.statusCode()!=200 || !res.body().equals(expected))
                    throw new AssertionError(res.statusCode()+" "+res.body());
                System.out.println("MVC_RESULT "+res.body());
            }
        }
    }
}
@Controller
class LocalController {
    @InitBinder void configure(WebDataBinder binder) {
        binder.registerCustomEditor(Boolean.class,new CustomBooleanEditor("ten","zero",false));
    }
    @ModelAttribute("label") String label() { return "model"; }
    @GetMapping("/ok") @ResponseBody String ok(@RequestParam("n") Boolean n,Model model) {
        return model.getAttribute("label")+" "+n;
    }
    @GetMapping("/error-example") @ResponseBody String example() { throw new IllegalStateException(); }
    @ExceptionHandler(IllegalStateException.class) @ResponseBody String handled() { return "handled"; }
}
