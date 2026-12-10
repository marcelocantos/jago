package audit.jpa;

import jakarta.persistence.*;
import org.springframework.boot.*;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.data.repository.*;

@SpringBootApplication
public class RepoBoot {
    public static void main(String[] args) { SpringApplication.run(RepoBoot.class,args); }
    @Bean ApplicationRunner verify(Rows rows,org.springframework.context.ApplicationContext ctx) {
        return args -> {
            System.out.println("REPOSITORY count="+rows.count()+" type="+rows.getClass().getName()+" excluded="+!ctx.containsBean("omitted"));
        };
    }
}
@Entity class Item { @Id Long id; }
@RepositoryDefinition(domainClass=Item.class,idClass=Long.class)
interface Rows { long count(); }
@NoRepositoryBean
@RepositoryDefinition(domainClass=Item.class,idClass=Long.class)
interface Omitted { long count(); }
