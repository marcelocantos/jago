package review2;

import com.fasterxml.jackson.annotation.JsonAlias;
import com.fasterxml.jackson.annotation.JsonCreator;
import com.fasterxml.jackson.annotation.JsonFormat;
import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonSubTypes;
import com.fasterxml.jackson.annotation.JsonTypeInfo;
import com.fasterxml.jackson.annotation.JsonUnwrapped;
import com.fasterxml.jackson.annotation.JsonValue;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalInt;
import java.util.UUID;

/** JSON shapes the round-2 review reads and writes through Spring's converter. */
final class JsonBeans {
    private JsonBeans() {}

    /** Field initialisers only. A read of {} must keep them. */
    public static class InitBean {
        private String alpha = "a";
        private String zeta = "z";
        private int count = 7;
        public String getAlpha() { return alpha; }
        public void setAlpha(String alpha) { this.alpha = alpha; }
        public String getZeta() { return zeta; }
        public void setZeta(String zeta) { this.zeta = zeta; }
        public int getCount() { return count; }
        public void setCount(int count) { this.count = count; }
    }

    /** Constructor overwrites the initialisers, and refuses one value. */
    public static class CtorBean {
        private String name = "init";
        private int n = 1;
        public CtorBean() { this.name = "ctor"; this.n = 2; }
        public String getName() { return name; }
        public void setName(String name) {
            if ("boom".equals(name)) {
                throw new IllegalArgumentException("name boom");
            }
            this.name = name;
        }
        public int getN() { return n; }
        public void setN(int n) { this.n = n; }
    }

    public record Rec(String id, int n) {}

    public static class CreatorProps {
        private final String a;
        private final String b;
        @JsonCreator
        public CreatorProps(@JsonProperty("a") String a, @JsonProperty("b") String b) {
            this.a = a;
            this.b = b == null ? "default-b" : b;
        }
        public String getA() { return a; }
        public String getB() { return b; }
    }

    public static class CreatorDelegating {
        private final String raw;
        @JsonCreator(mode = JsonCreator.Mode.DELEGATING)
        public CreatorDelegating(String raw) { this.raw = raw; }
        public String getRaw() { return raw; }
    }

    public static class AccessBean {
        private String shown = "s";
        private String hidden = "h";
        public String getShown() { return shown; }
        public void setShown(String shown) { this.shown = shown; }
        @JsonProperty(access = JsonProperty.Access.READ_ONLY)
        public String getHidden() { return hidden; }
        public void setHidden(String hidden) { this.hidden = hidden; }
        private String writeOnly;
        @JsonProperty(access = JsonProperty.Access.WRITE_ONLY)
        public String getWriteOnly() { return writeOnly; }
        public void setWriteOnly(String writeOnly) { this.writeOnly = writeOnly; }
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public static class IncludeNonNull {
        public String a;
        public String b;
    }

    @JsonInclude(JsonInclude.Include.NON_EMPTY)
    public static class IncludeNonEmpty {
        public String a;
        public List<String> items;
    }

    public static class FormatBean {
        @JsonFormat(shape = JsonFormat.Shape.STRING, pattern = "yyyy-MM-dd")
        public LocalDate day;
        @JsonFormat(shape = JsonFormat.Shape.STRING)
        public int code;
        public Kind kind;
        public enum Kind { Yes, no }
    }

    public static class ValueBean {
        private final String code;
        public ValueBean(String code) { this.code = code; }
        @JsonValue
        public String code() { return code; }
    }

    public static class Inner { public String x; public int y; }

    public static class UnwrappedBean {
        public String name;
        @JsonUnwrapped
        public Inner inner;
    }

    public static class AliasBean {
        @JsonAlias({"nm", "title"})
        public String name;
    }

    @JsonIgnoreProperties({"secret", "nope"})
    public static class IgnoreBean {
        public String name;
        public String secret;
    }

    @JsonTypeInfo(use = JsonTypeInfo.Id.NAME, include = JsonTypeInfo.As.PROPERTY, property = "kind")
    @JsonSubTypes({
        @JsonSubTypes.Type(value = Circle.class, name = "circle"),
        @JsonSubTypes.Type(value = Square.class, name = "square")
    })
    public static class Shape { public String color; }
    public static class Circle extends Shape { public int r; }
    public static class Square extends Shape { public int side; }

    public static class Dto { public String id; }

    public static class OptBean {
        public Optional<String> label;
        public OptionalInt n;
    }

    public static class NumBean {
        public BigDecimal dec;
        public BigInteger big;
        public float f;
        public double d;
        public long wide;
        public char ch;
        public byte[] raw;
        public UUID id;
    }

    public static class TimeBean {
        public LocalDate date;
        public LocalDateTime dateTime;
        public OffsetDateTime offset;
        public Instant instant;
    }

    public static class MapBean {
        public Map<String, String> str;
        public Map<Integer, String> ints;
    }

    public static class NullBean {
        public int n;
        public boolean flag;
        public List<String> items;
        public String s;
    }

    public static class Node {
        public String name;
        public Node self;
        public Node next;
    }
}
