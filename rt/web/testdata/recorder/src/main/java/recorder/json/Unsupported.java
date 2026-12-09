// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonAnyGetter;
import com.fasterxml.jackson.annotation.JsonAnySetter;
import com.fasterxml.jackson.annotation.JsonSubTypes;
import com.fasterxml.jackson.annotation.JsonTypeInfo;
import com.fasterxml.jackson.annotation.JsonUnwrapped;
import com.fasterxml.jackson.core.JsonGenerator;
import com.fasterxml.jackson.databind.JsonSerializer;
import com.fasterxml.jackson.databind.SerializerProvider;
import com.fasterxml.jackson.databind.annotation.JsonSerialize;
import java.io.IOException;
import java.util.LinkedHashMap;
import java.util.Map;
import recorder.web.Address;

/** Shapes rt/json must refuse by name rather than approximate. */
public class Unsupported {
    @JsonTypeInfo(use = JsonTypeInfo.Id.NAME, property = "type")
    @JsonSubTypes({@JsonSubTypes.Type(value = Circle.class, name = "circle"), @JsonSubTypes.Type(value = Square.class, name = "square")})
    public abstract static class Shape {
        public String label;
    }

    public static class Circle extends Shape {
        public double radius;
    }

    public static class Square extends Shape {
        public double side;
    }

    public static class Unwrapping {
        public String name;
        @JsonUnwrapped
        public Address address;
    }

    public static class AnyProps {
        public String fixed;
        private final Map<String, Object> rest = new LinkedHashMap<>();

        @JsonAnyGetter
        public Map<String, Object> getRest() { return rest; }

        @JsonAnySetter
        public void put(String k, Object v) { rest.put(k, v); }
    }

    public static class Upper extends JsonSerializer<String> {
        @Override
        public void serialize(String v, JsonGenerator g, SerializerProvider p) throws IOException {
            g.writeString(v.toUpperCase());
        }
    }

    public static class CustomSer {
        @JsonSerialize(using = Upper.class)
        public String shout;
    }

    public interface Abstract {
        String getName();
    }

    public static class NoCreator {
        private final String v;

        public NoCreator(String a, String b) { this.v = a + b; }

        public String getV() { return v; }
    }

    public static class Empty { }

    public static class GetterOnlyList {
        private final java.util.List<String> items = new java.util.ArrayList<>();

        public java.util.List<String> getItems() { return items; }
    }
}
