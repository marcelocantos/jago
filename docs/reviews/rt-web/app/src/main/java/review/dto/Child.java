package review.dto;

import jakarta.validation.constraints.NotBlank;

public class Child {
    private String city;

    @NotBlank
    public String getCity() { return city; }
    public void setCity(String city) { this.city = city; }
}
