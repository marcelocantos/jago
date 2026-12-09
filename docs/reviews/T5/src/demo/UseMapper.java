package demo;

public class UseMapper {
    public String describe(LombokPerson person) {
        LombokDto dto = LombokDto.builder().name(person.getName()).age(person.getAge()).build();
        person.ping();
        return dto.getName() + ":" + dto.getAge();
    }
}
