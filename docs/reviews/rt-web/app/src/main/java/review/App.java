package review;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication(scanBasePackages = {"review", "recorder.rec"})
public class App {
    public static void main(String[] args) {
        SpringApplication.run(App.class, args);
    }
}
