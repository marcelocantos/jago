// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import jakarta.validation.Valid;
import jakarta.validation.constraints.AssertTrue;
import jakarta.validation.constraints.DecimalMax;
import jakarta.validation.constraints.DecimalMin;
import jakarta.validation.constraints.Digits;
import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotEmpty;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Positive;
import jakarta.validation.constraints.PositiveOrZero;
import jakarta.validation.constraints.Size;
import java.math.BigDecimal;
import java.util.List;

public class ValidatedOrder {
    @NotBlank
    private String customer;

    @NotNull
    @Email
    private String email;

    @Size(min = 2, max = 8)
    private String code;

    @Pattern(regexp = "[A-Z]{2}-[0-9]{3}")
    private String reference;

    @Min(1)
    @Max(100)
    private int quantity;

    @NotNull
    @Positive
    private Integer priority;

    @PositiveOrZero
    private long discount;

    @NotNull
    @DecimalMin("0.01")
    @DecimalMax(value = "9999.99", inclusive = true)
    @Digits(integer = 4, fraction = 2)
    private BigDecimal total;

    @NotEmpty
    @Size(max = 3)
    private List<@NotBlank String> tags;

    @NotNull
    @Valid
    private Line first;

    @Valid
    private List<Line> lines;

    @AssertTrue(message = "terms must be accepted")
    private boolean accepted;

    @NotBlank(message = "note is required when present: {min}")
    @Size(min = 1, max = 5, message = "note length must be {min}..{max}")
    private String note = "ok";

    public static class Line {
        @NotBlank
        private String sku;

        @Min(value = 1, message = "at least one")
        private int count;

        public String getSku() { return sku; }
        public void setSku(String sku) { this.sku = sku; }
        public int getCount() { return count; }
        public void setCount(int count) { this.count = count; }
    }

    public String getCustomer() { return customer; }
    public void setCustomer(String customer) { this.customer = customer; }
    public String getEmail() { return email; }
    public void setEmail(String email) { this.email = email; }
    public String getCode() { return code; }
    public void setCode(String code) { this.code = code; }
    public String getReference() { return reference; }
    public void setReference(String reference) { this.reference = reference; }
    public int getQuantity() { return quantity; }
    public void setQuantity(int quantity) { this.quantity = quantity; }
    public Integer getPriority() { return priority; }
    public void setPriority(Integer priority) { this.priority = priority; }
    public long getDiscount() { return discount; }
    public void setDiscount(long discount) { this.discount = discount; }
    public BigDecimal getTotal() { return total; }
    public void setTotal(BigDecimal total) { this.total = total; }
    public List<String> getTags() { return tags; }
    public void setTags(List<String> tags) { this.tags = tags; }
    public Line getFirst() { return first; }
    public void setFirst(Line first) { this.first = first; }
    public List<Line> getLines() { return lines; }
    public void setLines(List<Line> lines) { this.lines = lines; }
    public boolean isAccepted() { return accepted; }
    public void setAccepted(boolean accepted) { this.accepted = accepted; }
    public String getNote() { return note; }
    public void setNote(String note) { this.note = note; }
}
