package demo;

import lombok.Builder;
import lombok.Value;

@Value
@Builder
public class LombokDto {
    String name;
    int age;
}
