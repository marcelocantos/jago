package demo;

import lombok.Builder;
import lombok.Value;

@Value
@Builder
public class PersonDto {
    String name;
    int age;
}
