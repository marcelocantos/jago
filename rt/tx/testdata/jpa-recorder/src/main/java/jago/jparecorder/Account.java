// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.jparecorder;

import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;

/**
 * The one entity, so that Hibernate starts and Spring Boot's
 * HibernateJpaConfiguration registers its transaction manager. No
 * scenario uses it: the operations under test use only JDBC.
 */
@Entity
@Table(name = "account")
public class Account {

    @Id
    private Integer id;

    private String owner;

    protected Account() {
    }

    public Integer getId() {
        return id;
    }

    public String getOwner() {
        return owner;
    }
}
