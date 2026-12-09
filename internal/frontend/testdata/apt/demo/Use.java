package demo;

public class Use {
    public String describe(Person p) {
        PersonDto d = PersonDto.builder().name(p.getName()).age(p.getAge()).build();
        return d.getName() + ":" + d.getAge() + ":" + p.equals(p);
    }
}
