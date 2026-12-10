package review3;

import java.nio.file.Files;
import java.nio.file.Path;
import jago.witness.MvcDump;
import org.springframework.boot.SpringApplication;

// Inspect both witness implementations on the same live, custom-converter application.
public class ProductionWitness {
    public static void main(String[] args) throws Exception {
        try (var ctx = SpringApplication.run(ReviewApp.class, "--spring.profiles.active=converter",
                "--server.address=127.0.0.1", "--server.port=0")) {
            var mapper = ctx.getBean(Class.forName(args[0]));
            var dump = MvcDump.mvc(ctx, new MvcDump.Needs());
            var json = mapper.getClass().getMethod("writeValueAsString", Object.class);
            Files.writeString(Path.of(args[1]), (String)json.invoke(mapper, dump));
            var adapter = ctx.getBean(org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.class);
            for (var converter : adapter.getMessageConverters()) {
                System.out.println("installed " + converter.getClass().getName());
            }
            System.out.println("witness keys " + dump.keySet());
        }
    }
}
