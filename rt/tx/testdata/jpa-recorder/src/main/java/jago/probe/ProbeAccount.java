// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.probe;

import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;

/**
 * One entity so a nested Boot start loads Hibernate. The scenarios do
 * not use it; the table is the recorder's account table.
 */
@Entity
@Table(name = "account")
public class ProbeAccount {

    @Id
    private Integer id;

    private String owner;

    protected ProbeAccount() {
    }
}
