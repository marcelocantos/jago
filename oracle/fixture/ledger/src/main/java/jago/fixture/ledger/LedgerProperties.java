// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * Settings of the ledger.
 *
 * @param riskUrl base URL of the risk service consulted before each transfer
 * @param topic Kafka topic that receives completed transfers
 * @param insufficientFundsCode error code returned when a transfer would overdraw
 */
@ConfigurationProperties(prefix = "ledger")
public record LedgerProperties(String riskUrl, String topic, String insufficientFundsCode) {
}
