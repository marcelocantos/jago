// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.net.URI;
import java.util.List;

import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

import jago.fixture.ledger.Model.AccountView;
import jago.fixture.ledger.Model.AdminAccountView;
import jago.fixture.ledger.Model.Transfer;
import jago.fixture.ledger.Model.TransferRequest;
import jago.fixture.ledger.Model.TransferView;

@RestController
public class LedgerController {
    private final LedgerStore store;
    private final AccountQueries accounts;
    private final TransferService transfers;

    public LedgerController(LedgerStore store, AccountQueries accounts, TransferService transfers) {
        this.store = store;
        this.accounts = accounts;
        this.transfers = transfers;
    }

    @GetMapping("/accounts")
    List<AccountView> list(@RequestHeader(value = Tenants.HEADER, required = false) String tenant) {
        return store.listAccounts(Tenants.require(tenant)).stream().map(AccountView::of).toList();
    }

    @GetMapping("/accounts/{id}")
    AccountView account(@RequestHeader(value = Tenants.HEADER, required = false) String tenant,
            @PathVariable String id) {
        return AccountView.of(accounts.get(Tenants.require(tenant), id));
    }

    @PostMapping("/transfers")
    ResponseEntity<TransferView> transfer(@RequestHeader(value = Tenants.HEADER, required = false) String tenant,
            @RequestBody TransferRequest req) {
        Transfer t = transfers.transfer(Tenants.require(tenant), req);
        return ResponseEntity.created(URI.create("/transfers/" + t.id())).body(TransferView.of(t));
    }

    @GetMapping("/transfers/{id}")
    TransferView getTransfer(@RequestHeader(value = Tenants.HEADER, required = false) String tenant,
            @PathVariable String id) {
        return TransferView.of(transfers.get(Tenants.require(tenant), id));
    }

    @GetMapping("/admin/accounts")
    List<AdminAccountView> all() {
        return store.allAccounts().stream().map(AdminAccountView::of).toList();
    }
}
