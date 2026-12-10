package review.dto;

import jakarta.validation.constraints.NotNull;

/** A constraint group, which the pack says it refuses by name. */
public class Item {
    private String name;

    @NotNull(groups = OnCreate.class)
    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
}
