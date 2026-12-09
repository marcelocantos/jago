// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.List;

/** A plain bean with getters and setters, as most services write them. */
public class Person {
    private Long id;
    private String name;
    private int age;
    private Boolean active;
    private BigDecimal balance;
    private LocalDate born;
    private Color favourite;
    private Address address;
    private List<String> tags;

    public Long getId() { return id; }
    public void setId(Long id) { this.id = id; }
    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
    public int getAge() { return age; }
    public void setAge(int age) { this.age = age; }
    public Boolean getActive() { return active; }
    public void setActive(Boolean active) { this.active = active; }
    public BigDecimal getBalance() { return balance; }
    public void setBalance(BigDecimal balance) { this.balance = balance; }
    public LocalDate getBorn() { return born; }
    public void setBorn(LocalDate born) { this.born = born; }
    public Color getFavourite() { return favourite; }
    public void setFavourite(Color favourite) { this.favourite = favourite; }
    public Address getAddress() { return address; }
    public void setAddress(Address address) { this.address = address; }
    public List<String> getTags() { return tags; }
    public void setTags(List<String> tags) { this.tags = tags; }
}
