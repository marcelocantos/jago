package review.json;

import com.fasterxml.jackson.annotation.JsonSubTypes;
import com.fasterxml.jackson.annotation.JsonTypeInfo;

@JsonTypeInfo(use = JsonTypeInfo.Id.NAME, property = "kind")
@JsonSubTypes({
    @JsonSubTypes.Type(value = Poly.Circle.class, name = "circle"),
    @JsonSubTypes.Type(value = Poly.Square.class, name = "square")
})
public abstract class Poly {
    public String label;
    public static class Circle extends Poly { public double radius; }
    public static class Square extends Poly { public double side; }
}
