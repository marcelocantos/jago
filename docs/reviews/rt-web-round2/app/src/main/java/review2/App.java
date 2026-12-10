package review2;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication(scanBasePackages = {"review2", "recorder.rec"})
public class App {
    public static void main(String[] args) {
        SpringApplication.run(App.class, args);
    }
}
