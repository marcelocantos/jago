package review.dto;

import jakarta.validation.Valid;
import jakarta.validation.constraints.Digits;
import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Positive;
import jakarta.validation.constraints.PositiveOrZero;
import jakarta.validation.constraints.Size;
import java.math.BigDecimal;

public class Form {
    private String name;
    private String code;
    private int qty;
    private String email;
    private String region;
    private Integer score;
    private int extra;
    private BigDecimal amount;
    private String token;
    private Child child;

    @NotNull @NotBlank
    public String getName() { return name; }
    public void setName(String name) { this.name = name; }

    @Size(min = 2, max = 4)
    public String getCode() { return code; }
    public void setCode(String code) { this.code = code; }

    @Min(1) @Max(10)
    public int getQty() { return qty; }
    public void setQty(int qty) { this.qty = qty; }

    @Email
    public String getEmail() { return email; }
    public void setEmail(String email) { this.email = email; }

    @Pattern(regexp = "[A-Z]{2}")
    public String getRegion() { return region; }
    public void setRegion(String region) { this.region = region; }

    @Positive
    public Integer getScore() { return score; }
    public void setScore(Integer score) { this.score = score; }

    @PositiveOrZero
    public int getExtra() { return extra; }
    public void setExtra(int extra) { this.extra = extra; }

    @Digits(integer = 2, fraction = 1)
    public BigDecimal getAmount() { return amount; }
    public void setAmount(BigDecimal amount) { this.amount = amount; }

    @Sku
    public String getToken() { return token; }
    public void setToken(String token) { this.token = token; }

    @Valid
    public Child getChild() { return child; }
    public void setChild(Child child) { this.child = child; }
}
