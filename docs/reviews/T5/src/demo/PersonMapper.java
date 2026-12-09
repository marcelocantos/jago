package demo;

import org.mapstruct.Mapper;

@Mapper
public interface PersonMapper {
    LombokDto toDto(LombokPerson person);
}
