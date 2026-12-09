# Pilot operations

Apache Fineract, pinned at `98fa00773b22bec7c7373e7de1b0eec542d888bf`. The corpus is not frozen. The clerk chose the three operations below. They were not executed. The server was stopped after the ready check.

Context path `/fineract-provider`. Jersey application path `/api`. A request path below is the context path plus the application path plus the resource path.

## Access rule on every API call

`SecurityConfig` matches `/api/**` and requires a fully authenticated user. HTTP Basic is enabled, CSRF is disabled, and the session policy is stateless. These four requests are permitted without authentication:

- `OPTIONS /api/**`
- `POST /api/*/authentication`
- `POST /api/*/password/forgot`
- `PUT /api/*/instance-mode`

A Fineract permission check, when the table names one, runs only after that filter has accepted the caller.

## How to read the table

`transactional` is `yes` when the resource method, or the one method it delegates to in the same class, contains `logCommandSource` or `@Transactional`. `PortfolioCommandSourceWritePlatformServiceImpl.logCommandSource` is not itself annotated `@Transactional`. The command handler it dispatches to is. For the datatable insert named below, that handler is `DatatableEntryWriteServiceImpl.createNewDatatableEntry`, which is `@Transactional` and calls `jdbcTemplate.update`.

`access rule` is the check named in that same chunk. `logCommandSource` loads the user with `authenticatedUser(wrapper)` and then calls `validateHasPermissionTo` on `action + "_" + entity` (`CommandWrapper.taskPermissionName`). Registering a datatable inserts permission codes `CREATE_<name>`, `CREATE_<name>_CHECKER`, `READ_<name>`, `UPDATE_<name>`, `UPDATE_<name>_CHECKER`, `DELETE_<name>`, and `DELETE_<name>_CHECKER`.

## Operations for T10

### JDBC write

`POST /fineract-provider/api/v1/datatables/{datatable}/{apptableId}`

Body is JSON. Include `dateFormat` and `locale` when a date column is sent. The project's own example body is a set of column values such as `BusinessDescription` and `Comment`.

Preconditions: `{datatable}` is a registered datatable, `{apptableId}` is an existing row of its application table, and the caller holds `CREATE_{datatable}`.

This reaches `DatatablesApiResource.createDatatableEntry`, which calls `logCommandSource` with action `CREATE` and entity equal to the datatable name. The handler `createNewDatatableEntry` is `@Transactional` and runs `jdbcTemplate.update` to insert the row.

Access rule: the filter requires an authenticated user on `/api/**`, and the command pipeline requires `CREATE_{datatable}`.

### Rollback

The same `POST`, sent again for a one-to-one datatable whose primary key is the application-table id, or sent with a value that violates a column constraint.

`jdbcTemplate.update` throws `DataAccessException`. `handleDataIntegrityIssues` rethrows through `ErrorHandler.getMappable`. The `@Transactional` handler rolls the insert back. From a second connection the new row is absent. A duplicate one-to-one entry is the case `handleDataIntegrityIssues` describes as an entry that already exists for that datatable and application-table id.

### Denied

`GET /fineract-provider/api/v1/clients` with no `Authorization` header.

The path is not in the permit list. The filter rejects it before `ClientsApiResource.retrieveAll` runs. Expected status is 401. An authenticated caller without `READ_CLIENT` would fail later, inside `validateHasReadPermission`; that is not this operation.

## Endpoints

| Method | Path | Writes | Transactional | Access rule | Resource |
| --- | --- | --- | --- | --- | --- |
| GET | /fineract-provider/api/v1/accounttransfers/template | no | no | validateHasReadPermission | AccountTransfersApiResource.java |
| POST | /fineract-provider/api/v1/accounttransfers | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountTransfersApiResource.java |
| GET | /fineract-provider/api/v1/accounttransfers | no | no | validateHasReadPermission | AccountTransfersApiResource.java |
| GET | /fineract-provider/api/v1/accounttransfers/{transferId} | no | no | validateHasReadPermission | AccountTransfersApiResource.java |
| GET | /fineract-provider/api/v1/accounttransfers/templateRefundByTransfer | no | no | validateHasReadPermission | AccountTransfersApiResource.java |
| POST | /fineract-provider/api/v1/accounttransfers/refundByTransfer | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountTransfersApiResource.java |
| POST | /fineract-provider/api/v1/accounttransfers/{accountTransferId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountTransfersApiResource.java |
| GET | /fineract-provider/api/v1/standinginstructions/template | no | no | SecurityFilterChain fullyAuthenticated | StandingInstructionApiResource.java |
| POST | /fineract-provider/api/v1/standinginstructions | yes | no | SecurityFilterChain fullyAuthenticated | StandingInstructionApiResource.java |
| PUT | /fineract-provider/api/v1/standinginstructions/{standingInstructionId} | yes | no | SecurityFilterChain fullyAuthenticated | StandingInstructionApiResource.java |
| GET | /fineract-provider/api/v1/standinginstructions | no | no | SecurityFilterChain fullyAuthenticated | StandingInstructionApiResource.java |
| GET | /fineract-provider/api/v1/standinginstructions/{standingInstructionId} | no | no | SecurityFilterChain fullyAuthenticated | StandingInstructionApiResource.java |
| GET | /fineract-provider/api/v1/standinginstructionrunhistory | no | no | SecurityFilterChain fullyAuthenticated | StandingInstructionHistoryApiResource.java |
| POST | /fineract-provider/api/v1/runaccruals | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccrualAccountingApiResource.java |
| GET | /fineract-provider/api/v1/glclosures | no | no | validateHasReadPermission | GLClosuresApiResource.java |
| GET | /fineract-provider/api/v1/glclosures/{glClosureId} | no | no | validateHasReadPermission | GLClosuresApiResource.java |
| POST | /fineract-provider/api/v1/glclosures | yes | no | SecurityFilterChain fullyAuthenticated | GLClosuresApiResource.java |
| PUT | /fineract-provider/api/v1/glclosures/{glClosureId} | yes | no | SecurityFilterChain fullyAuthenticated | GLClosuresApiResource.java |
| DELETE | /fineract-provider/api/v1/glclosures/{glClosureId} | yes | no | SecurityFilterChain fullyAuthenticated | GLClosuresApiResource.java |
| GET | /fineract-provider/api/v1/financialactivityaccounts/template | no | no | validateHasReadPermission | FinancialActivityAccountsApiResource.java |
| GET | /fineract-provider/api/v1/financialactivityaccounts | no | no | validateHasReadPermission | FinancialActivityAccountsApiResource.java |
| GET | /fineract-provider/api/v1/financialactivityaccounts/{mappingId} | no | no | validateHasReadPermission | FinancialActivityAccountsApiResource.java |
| POST | /fineract-provider/api/v1/financialactivityaccounts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FinancialActivityAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/financialactivityaccounts/{mappingId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FinancialActivityAccountsApiResource.java |
| DELETE | /fineract-provider/api/v1/financialactivityaccounts/{mappingId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FinancialActivityAccountsApiResource.java |
| GET | /fineract-provider/api/v1/glaccounts/template | no | no | validateHasReadPermission | GLAccountsApiResource.java |
| GET | /fineract-provider/api/v1/glaccounts | no | no | validateHasReadPermission | GLAccountsApiResource.java |
| GET | /fineract-provider/api/v1/glaccounts/{glAccountId} | no | no | validateHasReadPermission | GLAccountsApiResource.java |
| POST | /fineract-provider/api/v1/glaccounts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GLAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/glaccounts/{glAccountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GLAccountsApiResource.java |
| DELETE | /fineract-provider/api/v1/glaccounts/{glAccountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GLAccountsApiResource.java |
| GET | /fineract-provider/api/v1/glaccounts/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | GLAccountsApiResource.java |
| POST | /fineract-provider/api/v1/glaccounts/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | GLAccountsApiResource.java |
| POST | /fineract-provider/api/v1/provisioningentries | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningEntriesApiResource.java |
| POST | /fineract-provider/api/v1/provisioningentries/{entryId} | yes | no | authenticatedUser and validateHasPermissionTo | ProvisioningEntriesApiResource.java |
| GET | /fineract-provider/api/v1/provisioningentries/{entryId} | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningEntriesApiResource.java |
| GET | /fineract-provider/api/v1/provisioningentries/entries | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningEntriesApiResource.java |
| GET | /fineract-provider/api/v1/provisioningentries | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningEntriesApiResource.java |
| GET | /fineract-provider/api/v1/accountingrules/template | no | no | validateHasReadPermission | AccountingRuleApiResource.java |
| GET | /fineract-provider/api/v1/accountingrules | no | no | validateHasReadPermission | AccountingRuleApiResource.java |
| GET | /fineract-provider/api/v1/accountingrules/{accountingRuleId} | no | no | validateHasReadPermission | AccountingRuleApiResource.java |
| POST | /fineract-provider/api/v1/accountingrules | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountingRuleApiResource.java |
| PUT | /fineract-provider/api/v1/accountingrules/{accountingRuleId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountingRuleApiResource.java |
| DELETE | /fineract-provider/api/v1/accountingrules/{accountingRuleId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountingRuleApiResource.java |
| GET | /fineract-provider/api/v1/tellers | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId} | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| POST | /fineract-provider/api/v1/tellers | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| PUT | /fineract-provider/api/v1/tellers/{tellerId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| DELETE | /fineract-provider/api/v1/tellers/{tellerId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId}/cashiers | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId} | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/template | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| POST | /fineract-provider/api/v1/tellers/{tellerId}/cashiers | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| PUT | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| DELETE | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| POST | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId}/allocate | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| POST | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId}/settle | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId}/transactions | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId}/summaryandtransactions | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| GET | /fineract-provider/api/v1/tellers/{tellerId}/cashiers/{cashierId}/transactions/template | no | no | SecurityFilterChain fullyAuthenticated | TellerApiResource.java |
| GET | /fineract-provider/api/v1/charges | no | no | SecurityFilterChain fullyAuthenticated | ChargesApiResource.java |
| GET | /fineract-provider/api/v1/charges/{chargeId} | no | no | SecurityFilterChain fullyAuthenticated | ChargesApiResource.java |
| GET | /fineract-provider/api/v1/charges/template | no | no | SecurityFilterChain fullyAuthenticated | ChargesApiResource.java |
| POST | /fineract-provider/api/v1/charges | yes | no | SecurityFilterChain fullyAuthenticated | ChargesApiResource.java |
| PUT | /fineract-provider/api/v1/charges/{chargeId} | yes | no | SecurityFilterChain fullyAuthenticated | ChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/charges/{chargeId} | yes | no | SecurityFilterChain fullyAuthenticated | ChargesApiResource.java |
| GET | /fineract-provider/api/v1/jobs/names | no | no | SecurityFilterChain fullyAuthenticated | ConfigureBusinessStepApiResource.java |
| GET | /fineract-provider/api/v1/jobs/{jobName}/steps | no | no | SecurityFilterChain fullyAuthenticated | ConfigureBusinessStepApiResource.java |
| PUT | /fineract-provider/api/v1/jobs/{jobName}/steps | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ConfigureBusinessStepApiResource.java |
| GET | /fineract-provider/api/v1/jobs/{jobName}/available-steps | no | no | SecurityFilterChain fullyAuthenticated | ConfigureBusinessStepApiResource.java |
| POST | /fineract-provider/api/v1/batches | yes | no | authenticatedUser and validateHasPermissionTo | BatchApiResource.java |
| GET | /fineract-provider/api/v1/businessdate | no | no | SecurityFilterChain fullyAuthenticated | BusinessDateApiResource.java |
| GET | /fineract-provider/api/v1/businessdate/{type} | no | no | SecurityFilterChain fullyAuthenticated | BusinessDateApiResource.java |
| POST | /fineract-provider/api/v1/businessdate | yes | no | SecurityFilterChain fullyAuthenticated | BusinessDateApiResource.java |
| GET | /fineract-provider/api/v1/caches | no | no | SecurityFilterChain fullyAuthenticated | CacheApiResource.java |
| PUT | /fineract-provider/api/v1/caches | yes | no | SecurityFilterChain fullyAuthenticated | CacheApiResource.java |
| GET | /fineract-provider/api/v1/externalevents/configuration | no | no | SecurityFilterChain fullyAuthenticated | ExternalEventConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/externalevents/configuration | yes | no | SecurityFilterChain fullyAuthenticated | ExternalEventConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/internal/externalevents | no | no | SecurityFilterChain fullyAuthenticated | InternalExternalEventsApiResource.java |
| DELETE | /fineract-provider/api/v1/internal/externalevents | yes | no | SecurityFilterChain fullyAuthenticated | InternalExternalEventsApiResource.java |
| GET | /fineract-provider/api/v1/currencies | no | no | SecurityFilterChain fullyAuthenticated | CurrenciesApiResource.java |
| PUT | /fineract-provider/api/v1/currencies | yes | no | SecurityFilterChain fullyAuthenticated | CurrenciesApiResource.java |
| GET | /fineract-provider/api/v1/paymenttypes | no | no | SecurityFilterChain fullyAuthenticated | PaymentTypeApiResource.java |
| GET | /fineract-provider/api/v1/paymenttypes/{paymentTypeId} | no | no | SecurityFilterChain fullyAuthenticated | PaymentTypeApiResource.java |
| POST | /fineract-provider/api/v1/paymenttypes | yes | no | SecurityFilterChain fullyAuthenticated | PaymentTypeApiResource.java |
| PUT | /fineract-provider/api/v1/paymenttypes/{paymentTypeId} | yes | no | SecurityFilterChain fullyAuthenticated | PaymentTypeApiResource.java |
| DELETE | /fineract-provider/api/v1/paymenttypes/{paymentTypeId} | yes | no | SecurityFilterChain fullyAuthenticated | PaymentTypeApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/documents | no | no | SecurityFilterChain fullyAuthenticated | DocumentApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/documents/{documentId} | no | no | SecurityFilterChain fullyAuthenticated | DocumentApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/documents/{documentId}/attachment | no | no | SecurityFilterChain fullyAuthenticated | DocumentApiResource.java |
| POST | /fineract-provider/api/v1/{entityType}/{entityId}/documents | yes | no | SecurityFilterChain fullyAuthenticated | DocumentApiResource.java |
| PUT | /fineract-provider/api/v1/{entityType}/{entityId}/documents/{documentId} | yes | no | SecurityFilterChain fullyAuthenticated | DocumentApiResource.java |
| DELETE | /fineract-provider/api/v1/{entityType}/{entityId}/documents/{documentId} | yes | no | SecurityFilterChain fullyAuthenticated | DocumentApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/images | no | no | SecurityFilterChain fullyAuthenticated | ImagesApiResource.java |
| POST | /fineract-provider/api/v1/{entityType}/{entityId}/images | yes | no | SecurityFilterChain fullyAuthenticated | ImagesApiResource.java |
| PUT | /fineract-provider/api/v1/{entityType}/{entityId}/images | yes | no | SecurityFilterChain fullyAuthenticated | ImagesApiResource.java |
| DELETE | /fineract-provider/api/v1/{entityType}/{entityId}/images | yes | no | SecurityFilterChain fullyAuthenticated | ImagesApiResource.java |
| GET | /fineract-provider/api/v1/funds | no | no | validateHasReadPermission | FundsApiResource.java |
| POST | /fineract-provider/api/v1/funds | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FundsApiResource.java |
| GET | /fineract-provider/api/v1/funds/{fundId} | no | no | validateHasReadPermission | FundsApiResource.java |
| PUT | /fineract-provider/api/v1/funds/{fundId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FundsApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/loan-product/template | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnerLoanProductAttributesApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners/loan-product/{loanProductId}/attributes | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnerLoanProductAttributesApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/loan-product/{loanProductId}/attributes | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnerLoanProductAttributesApiResource.java |
| PUT | /fineract-provider/api/v1/external-asset-owners/loan-product/{loanProductId}/attributes/{id} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnerLoanProductAttributesApiResource.java |
| DELETE | /fineract-provider/api/v1/external-asset-owners/loan-product/{loanProductId}/attributes/{id} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnerLoanProductAttributesApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners/transfers/loans/{loanId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnersApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners/transfers/loans/external-id/{loanExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnersApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners/transfers/{id} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnersApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners/transfers/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/transfers | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/transfers/active-transfer | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/transfers/{transferId}/journal-entries | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/owners/external-id/{ownerExternalId}/journal-entries | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/loans/{loanId}/attributes | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners/loans/external-id/{loanExternalId}/attributes | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| PUT | /fineract-provider/api/v1/external-asset-owners/loans/{loanId}/attributes | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnersApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners/search | yes | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| POST | /fineract-provider/api/v1/external-asset-owners | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/external-asset-owners | no | no | SecurityFilterChain fullyAuthenticated | ExternalAssetOwnersApiResource.java |
| GET | /fineract-provider/api/v1/internal/cob/partitions/{partitionSize} | no | no | SecurityFilterChain fullyAuthenticated | InternalCOBApiResource.java |
| POST | /fineract-provider/api/v1/internal/cob/fast-forward-cob-date-of-loan/{loanId} | yes | no | SecurityFilterChain fullyAuthenticated | InternalCOBApiResource.java |
| POST | /fineract-provider/api/v1/internal/cob/loan-reprocess/{loanId} | yes | yes | SecurityFilterChain fullyAuthenticated | InternalCOBApiResource.java |
| POST | /fineract-provider/api/v1/internal/loans/{loanId}/place-lock/{lockOwner} | yes | no | SecurityFilterChain fullyAuthenticated | InternalLoanAccountLockApiResource.java |
| GET | /fineract-provider/api/v1/loans/locked | no | no | SecurityFilterChain fullyAuthenticated | LoanAccountLockApiResource.java |
| GET | /fineract-provider/api/v1/loans/oldest-cob-closed | no | no | SecurityFilterChain fullyAuthenticated | LoanCOBCatchUpApiResource.java |
| POST | /fineract-provider/api/v1/loans/catch-up | yes | no | SecurityFilterChain fullyAuthenticated | LoanCOBCatchUpApiResource.java |
| GET | /fineract-provider/api/v1/loans/is-catch-up-running | no | no | SecurityFilterChain fullyAuthenticated | LoanCOBCatchUpApiResource.java |
| GET | /fineract-provider/api/v1/delinquency/ranges | no | no | validateHasReadPermission | DelinquencyApiResource.java |
| GET | /fineract-provider/api/v1/delinquency/ranges/{delinquencyRangeId} | no | no | validateHasReadPermission | DelinquencyApiResource.java |
| POST | /fineract-provider/api/v1/delinquency/ranges | yes | yes | authenticatedUser and validateHasPermissionTo | DelinquencyApiResource.java |
| PUT | /fineract-provider/api/v1/delinquency/ranges/{delinquencyRangeId} | yes | yes | authenticatedUser and validateHasPermissionTo | DelinquencyApiResource.java |
| DELETE | /fineract-provider/api/v1/delinquency/ranges/{delinquencyRangeId} | yes | yes | authenticatedUser and validateHasPermissionTo | DelinquencyApiResource.java |
| GET | /fineract-provider/api/v1/delinquency/buckets/template | no | no | validateHasReadPermission | DelinquencyApiResource.java |
| GET | /fineract-provider/api/v1/delinquency/buckets | no | no | validateHasReadPermission | DelinquencyApiResource.java |
| GET | /fineract-provider/api/v1/delinquency/buckets/{delinquencyBucketId} | no | no | validateHasReadPermission | DelinquencyApiResource.java |
| POST | /fineract-provider/api/v1/delinquency/buckets | yes | yes | authenticatedUser and validateHasPermissionTo | DelinquencyApiResource.java |
| PUT | /fineract-provider/api/v1/delinquency/buckets/{delinquencyBucketId} | yes | yes | authenticatedUser and validateHasPermissionTo | DelinquencyApiResource.java |
| DELETE | /fineract-provider/api/v1/delinquency/buckets/{delinquencyBucketId} | yes | yes | authenticatedUser and validateHasPermissionTo | DelinquencyApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/interest-pauses | yes | yes | validateHasReadPermission | LoanInterestPauseApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/interest-pauses | yes | yes | validateHasReadPermission | LoanInterestPauseApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/interest-pauses | no | no | validateHasReadPermission | LoanInterestPauseApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/interest-pauses | no | no | validateHasReadPermission | LoanInterestPauseApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/interest-pauses/{variationId} | yes | yes | validateHasReadPermission | LoanInterestPauseApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/interest-pauses/{variationId} | yes | yes | validateHasReadPermission | LoanInterestPauseApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/interest-pauses/{variationId} | yes | yes | validateHasReadPermission | LoanInterestPauseApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/interest-pauses/{variationId} | yes | yes | validateHasReadPermission | LoanInterestPauseApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/schedule | yes | yes | validateHasReadPermission | LoanScheduleApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/guarantors/template | no | no | validateHasReadPermission | GuarantorsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/guarantors | no | no | validateHasReadPermission | GuarantorsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/guarantors/{guarantorId} | no | no | validateHasReadPermission | GuarantorsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/guarantors | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GuarantorsApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/guarantors/{guarantorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GuarantorsApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/guarantors/{guarantorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GuarantorsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/guarantors/accounts/template | no | no | validateHasReadPermission | GuarantorsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/guarantors/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | GuarantorsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/guarantors/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | GuarantorsApiResource.java |
| GET | /fineract-provider/api/v1/rescheduleloans/template | no | no | validateHasReadPermission | RescheduleLoansApiResource.java |
| GET | /fineract-provider/api/v1/rescheduleloans/{scheduleId} | no | no | validateHasReadPermission | RescheduleLoansApiResource.java |
| POST | /fineract-provider/api/v1/rescheduleloans | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RescheduleLoansApiResource.java |
| POST | /fineract-provider/api/v1/rescheduleloans/{scheduleId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RescheduleLoansApiResource.java |
| GET | /fineract-provider/api/v1/rescheduleloans | no | no | validateHasReadPermission | RescheduleLoansApiResource.java |
| POST | /fineract-provider/api/v1/loanproducts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanProductsApiResource.java |
| GET | /fineract-provider/api/v1/loanproducts | no | no | validateHasReadPermission | LoanProductsApiResource.java |
| GET | /fineract-provider/api/v1/loanproducts/template | no | no | validateHasReadPermission | LoanProductsApiResource.java |
| GET | /fineract-provider/api/v1/loanproducts/{productId} | no | no | validateHasReadPermission | LoanProductsApiResource.java |
| PUT | /fineract-provider/api/v1/loanproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanProductsApiResource.java |
| GET | /fineract-provider/api/v1/loanproducts/external-id/{externalProductId} | no | no | validateHasReadPermission | LoanProductsApiResource.java |
| PUT | /fineract-provider/api/v1/loanproducts/external-id/{externalProductId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanProductsApiResource.java |
| GET | /fineract-provider/api/v1/loanproducts/basic-details | no | no | validateHasReadPermission | LoanProductsDetailsApiResource.java |
| GET | /fineract-provider/api/v1/loanproducts/{productId}/productmix | no | no | SecurityFilterChain fullyAuthenticated | ProductMixApiResource.java |
| POST | /fineract-provider/api/v1/loanproducts/{productId}/productmix | yes | no | SecurityFilterChain fullyAuthenticated | ProductMixApiResource.java |
| PUT | /fineract-provider/api/v1/loanproducts/{productId}/productmix | yes | no | SecurityFilterChain fullyAuthenticated | ProductMixApiResource.java |
| DELETE | /fineract-provider/api/v1/loanproducts/{productId}/productmix | yes | no | SecurityFilterChain fullyAuthenticated | ProductMixApiResource.java |
| POST | /fineract-provider/api/v1/loan-originators | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorApiResource.java |
| GET | /fineract-provider/api/v1/loan-originators | no | no | validateHasReadPermission | LoanOriginatorApiResource.java |
| GET | /fineract-provider/api/v1/loan-originators/template | no | no | validateHasReadPermission | LoanOriginatorApiResource.java |
| GET | /fineract-provider/api/v1/loan-originators/{originatorId} | no | no | validateHasReadPermission | LoanOriginatorApiResource.java |
| GET | /fineract-provider/api/v1/loan-originators/external-id/{externalId} | no | no | validateHasReadPermission | LoanOriginatorApiResource.java |
| PUT | /fineract-provider/api/v1/loan-originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorApiResource.java |
| PUT | /fineract-provider/api/v1/loan-originators/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorApiResource.java |
| DELETE | /fineract-provider/api/v1/loan-originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorApiResource.java |
| DELETE | /fineract-provider/api/v1/loan-originators/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/originators | no | no | validateHasReadPermission | LoanOriginatorsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/originators | no | no | validateHasReadPermission | LoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanOriginatorsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/originators | no | no | validateHasReadPermission | WorkingCapitalLoanOriginatorsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/originators | no | no | validateHasReadPermission | WorkingCapitalLoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loans/{loanId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loans/{loanId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/originators/{originatorId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/originators/external-id/{originatorExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanOriginatorsApiResource.java |
| GET | /fineract-provider/api/v1/loans | no | no | validateHasReadPermission | LoanBuyDownFeeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/buydown-fees | no | no | validateHasReadPermission | LoanBuyDownFeeApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/buydown-fees/{loanTransactionId} | no | no | validateHasReadPermission | LoanBuyDownFeeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/buydown-fees/{loanTransactionId} | no | no | SecurityFilterChain fullyAuthenticated | LoanBuyDownFeeApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/buydown-fees/external-id/{loanTransactionExternalId} | no | no | SecurityFilterChain fullyAuthenticated | LoanBuyDownFeeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/buydown-fees/external-id/{loanTransactionExternalId} | no | no | SecurityFilterChain fullyAuthenticated | LoanBuyDownFeeApiResource.java |
| GET | /fineract-provider/api/v1/loans | no | no | validateHasReadPermission | LoanCapitalizedIncomeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/deferredincome | no | no | validateHasReadPermission | LoanCapitalizedIncomeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/capitalized-incomes | no | no | validateHasReadPermission | LoanCapitalizedIncomeApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/capitalized-incomes/{loanTransactionId} | no | no | validateHasReadPermission | LoanCapitalizedIncomeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/capitalized-incomes/{loanTransactionId} | no | no | SecurityFilterChain fullyAuthenticated | LoanCapitalizedIncomeApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/capitalized-incomes/external-id/{loanTransactionExternalId} | no | no | SecurityFilterChain fullyAuthenticated | LoanCapitalizedIncomeApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/capitalized-incomes/external-id/{loanTransactionExternalId} | no | no | SecurityFilterChain fullyAuthenticated | LoanCapitalizedIncomeApiResource.java |
| POST | /fineract-provider/api/v1/payoff-schedule-preview | yes | no | validateHasReadPermission | PayoffSchedulePreviewApiResource.java |
| GET | /fineract-provider/api/v1/internal/loan/progressive/{loanId}/model | no | no | SecurityFilterChain fullyAuthenticated | InternalProgressiveLoanApiResource.java |
| POST | /fineract-provider/api/v1/internal/loan/progressive/{loanId}/model | yes | yes | SecurityFilterChain fullyAuthenticated | InternalProgressiveLoanApiResource.java |
| DELETE | /fineract-provider/api/v1/internal/loan/progressive/{loanId}/model | yes | yes | SecurityFilterChain fullyAuthenticated | InternalProgressiveLoanApiResource.java |
| GET | /fineract-provider/api/v1/journalentries | no | no | SecurityFilterChain fullyAuthenticated | JournalEntriesApiResource.java |
| GET | /fineract-provider/api/v1/journalentries/{journalEntryId} | no | no | validateHasReadPermission | JournalEntriesApiResource.java |
| POST | /fineract-provider/api/v1/journalentries | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | JournalEntriesApiResource.java |
| POST | /fineract-provider/api/v1/journalentries/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | JournalEntriesApiResource.java |
| GET | /fineract-provider/api/v1/journalentries/provisioning | no | no | authenticatedUser and validateHasPermissionTo | JournalEntriesApiResource.java |
| GET | /fineract-provider/api/v1/journalentries/openingbalance | no | no | validateHasReadPermission | JournalEntriesApiResource.java |
| GET | /fineract-provider/api/v1/journalentries/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | JournalEntriesApiResource.java |
| POST | /fineract-provider/api/v1/journalentries/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | JournalEntriesApiResource.java |
| GET | /fineract-provider/api/v1/adhocquery | no | no | authenticatedUser and validateHasPermissionTo | AdHocApiResource.java |
| GET | /fineract-provider/api/v1/adhocquery/template | no | no | authenticatedUser and validateHasPermissionTo | AdHocApiResource.java |
| POST | /fineract-provider/api/v1/adhocquery | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AdHocApiResource.java |
| GET | /fineract-provider/api/v1/adhocquery/{adHocId} | no | no | authenticatedUser and validateHasPermissionTo | AdHocApiResource.java |
| PUT | /fineract-provider/api/v1/adhocquery/{adHocId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AdHocApiResource.java |
| DELETE | /fineract-provider/api/v1/adhocquery/{adHocId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AdHocApiResource.java |
| GET | /fineract-provider/api/v1/audits | no | no | validateHasReadPermission | AuditsApiResource.java |
| GET | /fineract-provider/api/v1/audits/{auditId} | no | no | validateHasReadPermission | AuditsApiResource.java |
| GET | /fineract-provider/api/v1/audits/searchtemplate | no | no | validateHasReadPermission | AuditsApiResource.java |
| GET | /fineract-provider/api/v1/makercheckers | no | no | SecurityFilterChain fullyAuthenticated | MakercheckersApiResource.java |
| GET | /fineract-provider/api/v1/makercheckers/searchtemplate | no | no | SecurityFilterChain fullyAuthenticated | MakercheckersApiResource.java |
| POST | /fineract-provider/api/v1/makercheckers/{auditId} | yes | no | SecurityFilterChain fullyAuthenticated | MakercheckersApiResource.java |
| DELETE | /fineract-provider/api/v1/makercheckers/{auditId} | yes | no | SecurityFilterChain fullyAuthenticated | MakercheckersApiResource.java |
| GET | /fineract-provider/api/v2/audits | no | no | validateHasReadPermission | AuditsV2ApiResource.java |
| GET | /fineract-provider/api/template | no | no | validateHasReadPermission | AccountNumberFormatsApiResource.java |
| GET | /fineract-provider/api | no | no | validateHasReadPermission | AccountNumberFormatsApiResource.java |
| GET | /fineract-provider/api/{accountNumberFormatId} | no | no | validateHasReadPermission | AccountNumberFormatsApiResource.java |
| POST | /fineract-provider/api | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountNumberFormatsApiResource.java |
| PUT | /fineract-provider/api/{accountNumberFormatId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountNumberFormatsApiResource.java |
| DELETE | /fineract-provider/api/{accountNumberFormatId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | AccountNumberFormatsApiResource.java |
| GET | /fineract-provider/api/v1/imports | no | no | SecurityFilterChain fullyAuthenticated | BulkImportApiResource.java |
| GET | /fineract-provider/api/v1/imports/getOutputTemplateLocation | no | no | SecurityFilterChain fullyAuthenticated | BulkImportApiResource.java |
| GET | /fineract-provider/api/v1/imports/downloadOutputTemplate | no | no | SecurityFilterChain fullyAuthenticated | BulkImportApiResource.java |
| GET | /fineract-provider/api/v1/email | no | no | validateHasReadPermission | EmailApiResource.java |
| GET | /fineract-provider/api/v1/email/pendingEmail | no | no | validateHasReadPermission | EmailApiResource.java |
| GET | /fineract-provider/api/v1/email/sentEmail | no | no | validateHasReadPermission | EmailApiResource.java |
| GET | /fineract-provider/api/v1/email/messageByStatus | no | no | validateHasReadPermission | EmailApiResource.java |
| GET | /fineract-provider/api/v1/email/failedEmail | no | no | validateHasReadPermission | EmailApiResource.java |
| POST | /fineract-provider/api/v1/email | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailApiResource.java |
| GET | /fineract-provider/api/v1/email/{resourceId} | no | no | SecurityFilterChain fullyAuthenticated | EmailApiResource.java |
| PUT | /fineract-provider/api/v1/email/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailApiResource.java |
| DELETE | /fineract-provider/api/v1/email/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailApiResource.java |
| GET | /fineract-provider/api/v1/email/campaign/{resourceId} | no | no | validateHasReadPermission | EmailCampaignApiResource.java |
| GET | /fineract-provider/api/v1/email/campaign | no | no | validateHasReadPermission | EmailCampaignApiResource.java |
| POST | /fineract-provider/api/v1/email/campaign | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailCampaignApiResource.java |
| PUT | /fineract-provider/api/v1/email/campaign/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailCampaignApiResource.java |
| POST | /fineract-provider/api/v1/email/campaign/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailCampaignApiResource.java |
| POST | /fineract-provider/api/v1/email/campaign/preview | yes | no | validateHasReadPermission | EmailCampaignApiResource.java |
| GET | /fineract-provider/api/v1/email/campaign/template | no | no | validateHasReadPermission | EmailCampaignApiResource.java |
| GET | /fineract-provider/api/v1/email/campaign/template/{resourceId} | no | no | validateHasReadPermission | EmailCampaignApiResource.java |
| DELETE | /fineract-provider/api/v1/email/campaign/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailCampaignApiResource.java |
| GET | /fineract-provider/api/v1/email/configuration | no | no | validateHasReadPermission | EmailConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/email/configuration | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EmailConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/smscampaigns/template | no | no | validateHasReadPermission | SmsCampaignApiResource.java |
| POST | /fineract-provider/api/v1/smscampaigns | yes | yes | authenticatedUser and validateHasPermissionTo | SmsCampaignApiResource.java |
| GET | /fineract-provider/api/v1/smscampaigns/{resourceId} | no | no | validateHasReadPermission | SmsCampaignApiResource.java |
| GET | /fineract-provider/api/v1/smscampaigns | no | no | validateHasReadPermission | SmsCampaignApiResource.java |
| PUT | /fineract-provider/api/v1/smscampaigns/{campaignId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SmsCampaignApiResource.java |
| POST | /fineract-provider/api/v1/smscampaigns/{campaignId} | yes | no | SecurityFilterChain fullyAuthenticated | SmsCampaignApiResource.java |
| POST | /fineract-provider/api/v1/smscampaigns/preview | yes | no | validateHasReadPermission | SmsCampaignApiResource.java |
| DELETE | /fineract-provider/api/v1/smscampaigns/{campaignId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SmsCampaignApiResource.java |
| GET | /fineract-provider/api/v1/codes/{codeId}/codevalues | no | no | validateHasReadPermission | CodeValuesApiResource.java |
| GET | /fineract-provider/api/v1/codes/{codeId}/codevalues/{codeValueId} | no | no | validateHasReadPermission | CodeValuesApiResource.java |
| POST | /fineract-provider/api/v1/codes/{codeId}/codevalues | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodeValuesApiResource.java |
| PUT | /fineract-provider/api/v1/codes/{codeId}/codevalues/{codeValueId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodeValuesApiResource.java |
| DELETE | /fineract-provider/api/v1/codes/{codeId}/codevalues/{codeValueId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodeValuesApiResource.java |
| GET | /fineract-provider/api/v1/codes/name/{codeName}/codevalues | no | no | validateHasReadPermission | CodeValuesApiResource.java |
| GET | /fineract-provider/api/v1/codes/name/{codeName}/codevalues/{codeValueId} | no | no | validateHasReadPermission | CodeValuesApiResource.java |
| POST | /fineract-provider/api/v1/codes/name/{codeName}/codevalues | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodeValuesApiResource.java |
| PUT | /fineract-provider/api/v1/codes/name/{codeName}/codevalues/{codeValueId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodeValuesApiResource.java |
| DELETE | /fineract-provider/api/v1/codes/name/{codeName}/codevalues/{codeValueId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodeValuesApiResource.java |
| GET | /fineract-provider/api/v1/codes | no | no | validateHasReadPermission | CodesApiResource.java |
| POST | /fineract-provider/api/v1/codes | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodesApiResource.java |
| GET | /fineract-provider/api/v1/codes/{codeId} | no | no | SecurityFilterChain fullyAuthenticated | CodesApiResource.java |
| GET | /fineract-provider/api/v1/codes/name/{codeName} | no | no | SecurityFilterChain fullyAuthenticated | CodesApiResource.java |
| PUT | /fineract-provider/api/v1/codes/{codeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodesApiResource.java |
| DELETE | /fineract-provider/api/v1/codes/{codeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CodesApiResource.java |
| GET | /fineract-provider/api/v1/externalservice/{servicename} | no | no | validateHasReadPermission | ExternalServicesConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/externalservice/{servicename} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ExternalServicesConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/configurations | no | no | validateHasReadPermission | GlobalConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/configurations/{configId} | no | no | validateHasReadPermission | GlobalConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/configurations/name/{name} | no | no | validateHasReadPermission | GlobalConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/configurations/{configId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GlobalConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/configurations/name/{configName} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | GlobalConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/internal/configurations/name/{configName}/value/{configValue} | yes | no | SecurityFilterChain fullyAuthenticated | InternalConfigurationsApiResource.java |
| GET | /fineract-provider/api/v1/CreditBureauConfiguration | no | no | validateHasReadPermission | CreditBureauConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/CreditBureauConfiguration/mappings | no | no | validateHasReadPermission | CreditBureauConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/CreditBureauConfiguration/organisationCreditBureau | no | no | validateHasReadPermission | CreditBureauConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/CreditBureauConfiguration/config/{organisationCreditBureauId} | no | no | validateHasReadPermission | CreditBureauConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/CreditBureauConfiguration/loanProduct | no | no | validateHasReadPermission | CreditBureauConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/CreditBureauConfiguration/loanProduct/{loanProductId} | no | no | validateHasReadPermission | CreditBureauConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/CreditBureauConfiguration/organisationCreditBureau | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/CreditBureauConfiguration/mappings | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauConfigurationApiResource.java |
| POST | /fineract-provider/api/v1/CreditBureauConfiguration/organisationCreditBureau/{organisationCreditBureauId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauConfigurationApiResource.java |
| POST | /fineract-provider/api/v1/CreditBureauConfiguration/mappings/{organisationCreditBureauId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauConfigurationApiResource.java |
| POST | /fineract-provider/api/v1/CreditBureauConfiguration/configuration/{creditBureauId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/CreditBureauConfiguration/configuration/{configurationId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauConfigurationApiResource.java |
| POST | /fineract-provider/api/v1/creditBureauIntegration/creditReport | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauIntegrationApiResource.java |
| POST | /fineract-provider/api/v1/creditBureauIntegration/addCreditReport | yes | no | SecurityFilterChain fullyAuthenticated | CreditBureauIntegrationApiResource.java |
| POST | /fineract-provider/api/v1/creditBureauIntegration/saveCreditReport | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauIntegrationApiResource.java |
| GET | /fineract-provider/api/v1/creditBureauIntegration/creditReport/{creditBureauId} | no | no | authenticatedUser and validateHasPermissionTo | CreditBureauIntegrationApiResource.java |
| DELETE | /fineract-provider/api/v1/creditBureauIntegration/deleteCreditReport/{creditBureauId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CreditBureauIntegrationApiResource.java |
| GET | /fineract-provider/api/v1/datatables | no | no | SecurityFilterChain fullyAuthenticated | DatatablesApiResource.java |
| POST | /fineract-provider/api/v1/datatables | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| PUT | /fineract-provider/api/v1/datatables/{datatableName} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| DELETE | /fineract-provider/api/v1/datatables/{datatableName} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| POST | /fineract-provider/api/v1/datatables/register/{datatable}/{apptable} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| POST | /fineract-provider/api/v1/datatables/deregister/{datatable} | yes | no | SecurityFilterChain fullyAuthenticated | DatatablesApiResource.java |
| GET | /fineract-provider/api/v1/datatables/{datatable} | no | no | SecurityFilterChain fullyAuthenticated | DatatablesApiResource.java |
| GET | /fineract-provider/api/v1/datatables/{datatable}/query | no | no | validateHasDatatableReadPermission | DatatablesApiResource.java |
| POST | /fineract-provider/api/v1/datatables/{datatable}/query | yes | no | SecurityFilterChain fullyAuthenticated | DatatablesApiResource.java |
| GET | /fineract-provider/api/v1/datatables/{datatable}/{apptableId} | no | no | validateHasDatatableReadPermission | DatatablesApiResource.java |
| GET | /fineract-provider/api/v1/datatables/{datatable}/{apptableId}/{datatableId} | no | no | validateHasDatatableReadPermission | DatatablesApiResource.java |
| POST | /fineract-provider/api/v1/datatables/{datatable}/{apptableId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| PUT | /fineract-provider/api/v1/datatables/{datatable}/{apptableId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| PUT | /fineract-provider/api/v1/datatables/{datatable}/{apptableId}/{datatableId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| DELETE | /fineract-provider/api/v1/datatables/{datatable}/{apptableId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | DatatablesApiResource.java |
| DELETE | /fineract-provider/api/v1/datatables/{datatable}/{apptableId}/{datatableId} | yes | no | SecurityFilterChain fullyAuthenticated | DatatablesApiResource.java |
| GET | /fineract-provider/api/v1/entityDatatableChecks | no | no | SecurityFilterChain fullyAuthenticated | EntityDatatableChecksApiResource.java |
| GET | /fineract-provider/api/v1/entityDatatableChecks/template | no | no | SecurityFilterChain fullyAuthenticated | EntityDatatableChecksApiResource.java |
| POST | /fineract-provider/api/v1/entityDatatableChecks | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EntityDatatableChecksApiResource.java |
| DELETE | /fineract-provider/api/v1/entityDatatableChecks/{entityDatatableCheckId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | EntityDatatableChecksApiResource.java |
| GET | /fineract-provider/api/v1/reports | no | no | validateHasReadPermission | ReportsApiResource.java |
| GET | /fineract-provider/api/v1/reports/{id} | no | no | validateHasReadPermission | ReportsApiResource.java |
| GET | /fineract-provider/api/v1/reports/template | no | no | validateHasReadPermission | ReportsApiResource.java |
| POST | /fineract-provider/api/v1/reports | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ReportsApiResource.java |
| PUT | /fineract-provider/api/v1/reports/{id} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ReportsApiResource.java |
| DELETE | /fineract-provider/api/v1/reports/{id} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ReportsApiResource.java |
| GET | /fineract-provider/api/v1/runreports/availableExports/{reportName} | no | no | SecurityFilterChain fullyAuthenticated | RunreportsApiResource.java |
| GET | /fineract-provider/api/v1/runreports/{reportName} | no | no | SecurityFilterChain fullyAuthenticated | RunreportsApiResource.java |
| GET | /fineract-provider/api/v1/entitytoentitymapping | no | no | validateHasReadPermission | FineractEntityApiResource.java |
| GET | /fineract-provider/api/v1/entitytoentitymapping/{mapId} | no | no | validateHasReadPermission | FineractEntityApiResource.java |
| GET | /fineract-provider/api/v1/entitytoentitymapping/{mapId}/{fromId}/{toId} | no | no | validateHasReadPermission | FineractEntityApiResource.java |
| POST | /fineract-provider/api/v1/entitytoentitymapping/{relId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FineractEntityApiResource.java |
| PUT | /fineract-provider/api/v1/entitytoentitymapping/{mapId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FineractEntityApiResource.java |
| DELETE | /fineract-provider/api/v1/entitytoentitymapping/{mapId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FineractEntityApiResource.java |
| GET | /fineract-provider/api/v1/hooks | no | no | SecurityFilterChain fullyAuthenticated | HookApiResource.java |
| GET | /fineract-provider/api/v1/hooks/{hookId} | no | no | SecurityFilterChain fullyAuthenticated | HookApiResource.java |
| GET | /fineract-provider/api/v1/hooks/template | no | no | SecurityFilterChain fullyAuthenticated | HookApiResource.java |
| POST | /fineract-provider/api/v1/hooks | yes | no | SecurityFilterChain fullyAuthenticated | HookApiResource.java |
| PUT | /fineract-provider/api/v1/hooks/{hookId} | yes | no | SecurityFilterChain fullyAuthenticated | HookApiResource.java |
| DELETE | /fineract-provider/api/v1/hooks/{hookId} | yes | no | SecurityFilterChain fullyAuthenticated | HookApiResource.java |
| PUT | /fineract-provider/api/v1/instance-mode | yes | no | SecurityFilterChain fullyAuthenticated | InstanceModeApiResource.java |
| POST | /fineract-provider/api/v1/jobs/{jobName}/inline | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InlineJobApiResource.java |
| GET | /fineract-provider/api/v1/scheduler | no | no | validateHasReadPermission | SchedulerApiResource.java |
| POST | /fineract-provider/api/v1/scheduler | yes | no | authenticatedUser and validateHasPermissionTo | SchedulerApiResource.java |
| GET | /fineract-provider/api/v1/jobs | no | no | validateHasReadPermission | SchedulerJobApiResource.java |
| GET | /fineract-provider/api/v1/jobs | no | no | SecurityFilterChain fullyAuthenticated | SchedulerJobApiResource.java |
| POST | /fineract-provider/api/v1/jobs | yes | no | SecurityFilterChain fullyAuthenticated | SchedulerJobApiResource.java |
| PUT | /fineract-provider/api/v1/jobs/{jobId} | yes | no | SecurityFilterChain fullyAuthenticated | SchedulerJobApiResource.java |
| PUT | /fineract-provider/api/v1/jobs | yes | no | SecurityFilterChain fullyAuthenticated | SchedulerJobApiResource.java |
| POST | /fineract-provider/api | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ReportMailingJobApiResource.java |
| PUT | /fineract-provider/api/{entityId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ReportMailingJobApiResource.java |
| DELETE | /fineract-provider/api/{entityId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ReportMailingJobApiResource.java |
| GET | /fineract-provider/api/{entityId} | no | no | validateHasReadPermission | ReportMailingJobApiResource.java |
| GET | /fineract-provider/api/template | no | no | validateHasReadPermission | ReportMailingJobApiResource.java |
| GET | /fineract-provider/api | no | no | validateHasReadPermission | ReportMailingJobApiResource.java |
| GET | /fineract-provider/api | no | no | validateHasReadPermission | ReportMailingJobRunHistoryApiResource.java |
| GET | /fineract-provider/api/v1/sms | no | no | validateHasReadPermission | SmsApiResource.java |
| POST | /fineract-provider/api/v1/sms | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SmsApiResource.java |
| GET | /fineract-provider/api/v1/sms/{resourceId} | no | no | SecurityFilterChain fullyAuthenticated | SmsApiResource.java |
| GET | /fineract-provider/api/v1/sms/{campaignId}/messageByStatus | no | no | validateHasReadPermission | SmsApiResource.java |
| PUT | /fineract-provider/api/v1/sms/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SmsApiResource.java |
| DELETE | /fineract-provider/api/v1/sms/{resourceId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SmsApiResource.java |
| GET | /fineract-provider/api/v1/likelihood/{ppiName} | no | no | validateHasReadPermission | LikelihoodApiResource.java |
| GET | /fineract-provider/api/v1/likelihood/{ppiName}/{likelihoodId} | no | no | validateHasReadPermission | LikelihoodApiResource.java |
| PUT | /fineract-provider/api/v1/likelihood/{ppiName}/{likelihoodId} | yes | yes | validateHasReadPermission | LikelihoodApiResource.java |
| GET | /fineract-provider/api/v1/povertyLine/{ppiName} | no | no | validateHasReadPermission | PovertyLineApiResource.java |
| GET | /fineract-provider/api/v1/povertyLine/{ppiName}/{likelihoodId} | no | no | validateHasReadPermission | PovertyLineApiResource.java |
| GET | /fineract-provider/api/v1/survey | no | no | validateHasReadPermission | SurveyApiResource.java |
| GET | /fineract-provider/api/v1/survey/{surveyName} | no | no | validateHasReadPermission | SurveyApiResource.java |
| POST | /fineract-provider/api/v1/survey/{surveyName}/{apptableId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SurveyApiResource.java |
| GET | /fineract-provider/api/v1/survey/{surveyName}/{clientId} | no | no | validateHasReadPermission | SurveyApiResource.java |
| GET | /fineract-provider/api/v1/survey/{surveyName}/{clientId}/{entryId} | no | no | validateHasReadPermission | SurveyApiResource.java |
| PUT | /fineract-provider/api/v1/survey/register/{surveyName}/{apptable} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SurveyApiResource.java |
| DELETE | /fineract-provider/api/v1/survey/{surveyName}/{clientId}/{fulfilledId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SurveyApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/health | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/accounts/{accountId} | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/accounts/{accountId}/transactions | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/accounts/{accountId}/identifiers | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/parties/{idType}/{idValue} | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/parties/{idType}/{idValue}/{subIdOrType} | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/parties/{idType}/{idValue} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/parties/{idType}/{idValue}/{subIdOrType} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| DELETE | /fineract-provider/api/v1/interoperation/parties/{idType}/{idValue} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| DELETE | /fineract-provider/api/v1/interoperation/parties/{idType}/{idValue}/{subIdOrType} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/transactions/{transactionCode}/requests/{requestCode} | no | no | validateHasReadPermission | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/requests | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/transactions/{transactionCode}/quotes/{quoteCode} | no | no | validateHasReadPermission | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/quotes | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/transactions/{transactionCode}/transfers/{transferCode} | no | no | validateHasReadPermission | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/transfers | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | InteropApiResource.java |
| GET | /fineract-provider/api/v1/interoperation/accounts/{accountId}/kyc | no | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/transactions/{accountId}/disburse | yes | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| POST | /fineract-provider/api/v1/interoperation/transactions/{accountId}/loanrepayment | yes | no | SecurityFilterChain fullyAuthenticated | InteropApiResource.java |
| GET | /fineract-provider/api/v1/notifications | no | no | authenticatedUser and validateHasPermissionTo | NotificationApiResource.java |
| PUT | /fineract-provider/api/v1/notifications | yes | no | authenticatedUser and validateHasPermissionTo | NotificationApiResource.java |
| POST | /fineract-provider/api/v1/holidays | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | HolidaysApiResource.java |
| POST | /fineract-provider/api/v1/holidays/{holidayId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | HolidaysApiResource.java |
| GET | /fineract-provider/api/v1/holidays/{holidayId} | no | no | validateHasReadPermission | HolidaysApiResource.java |
| PUT | /fineract-provider/api/v1/holidays/{holidayId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | HolidaysApiResource.java |
| DELETE | /fineract-provider/api/v1/holidays/{holidayId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | HolidaysApiResource.java |
| GET | /fineract-provider/api/v1/holidays | no | no | validateHasReadPermission | HolidaysApiResource.java |
| GET | /fineract-provider/api/v1/holidays/template | no | no | validateHasReadPermission | HolidaysApiResource.java |
| GET | /fineract-provider/api/v1/officetransactions | no | no | validateHasReadPermission | OfficeTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/officetransactions/template | no | no | validateHasReadPermission | OfficeTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/officetransactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | OfficeTransactionsApiResource.java |
| DELETE | /fineract-provider/api/v1/officetransactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | OfficeTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/offices | no | no | validateHasReadPermission | OfficesApiResource.java |
| GET | /fineract-provider/api/v1/offices/template | no | no | validateHasReadPermission | OfficesApiResource.java |
| POST | /fineract-provider/api/v1/offices | yes | no | SecurityFilterChain fullyAuthenticated | OfficesApiResource.java |
| GET | /fineract-provider/api/v1/offices/{officeId} | no | no | validateHasReadPermission | OfficesApiResource.java |
| GET | /fineract-provider/api/v1/offices/external-id/{externalId} | no | no | validateHasReadPermission | OfficesApiResource.java |
| PUT | /fineract-provider/api/v1/offices/{officeId} | yes | no | SecurityFilterChain fullyAuthenticated | OfficesApiResource.java |
| PUT | /fineract-provider/api/v1/offices/external-id/{externalId} | yes | no | SecurityFilterChain fullyAuthenticated | OfficesApiResource.java |
| GET | /fineract-provider/api/v1/offices/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | OfficesApiResource.java |
| POST | /fineract-provider/api/v1/offices/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | OfficesApiResource.java |
| GET | /fineract-provider/api/v1/provisioningcategory | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningCategoryApiResource.java |
| POST | /fineract-provider/api/v1/provisioningcategory | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningCategoryApiResource.java |
| PUT | /fineract-provider/api/v1/provisioningcategory/{categoryId} | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningCategoryApiResource.java |
| DELETE | /fineract-provider/api/v1/provisioningcategory/{categoryId} | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningCategoryApiResource.java |
| GET | /fineract-provider/api/v1/provisioningcriteria/template | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningCriteriaApiResource.java |
| GET | /fineract-provider/api/v1/provisioningcriteria/{criteriaId} | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningCriteriaApiResource.java |
| GET | /fineract-provider/api/v1/provisioningcriteria | no | no | authenticatedUser and validateHasPermissionTo | ProvisioningCriteriaApiResource.java |
| POST | /fineract-provider/api/v1/provisioningcriteria | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningCriteriaApiResource.java |
| PUT | /fineract-provider/api/v1/provisioningcriteria/{criteriaId} | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningCriteriaApiResource.java |
| DELETE | /fineract-provider/api/v1/provisioningcriteria/{criteriaId} | yes | yes | authenticatedUser and validateHasPermissionTo | ProvisioningCriteriaApiResource.java |
| GET | /fineract-provider/api/v1/staff | no | no | SecurityFilterChain fullyAuthenticated | StaffApiResource.java |
| GET | /fineract-provider/api/v1/staff/{staffId} | no | no | SecurityFilterChain fullyAuthenticated | StaffApiResource.java |
| GET | /fineract-provider/api/v1/staff/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | StaffApiResource.java |
| POST | /fineract-provider/api/v1/staff | yes | no | SecurityFilterChain fullyAuthenticated | StaffApiResource.java |
| PUT | /fineract-provider/api/v1/staff/{staffId} | yes | no | SecurityFilterChain fullyAuthenticated | StaffApiResource.java |
| POST | /fineract-provider/api/v1/staff/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | StaffApiResource.java |
| GET | /fineract-provider/api/v1/workingdays | no | no | SecurityFilterChain fullyAuthenticated | WorkingDaysApiResource.java |
| PUT | /fineract-provider/api/v1/workingdays | yes | no | SecurityFilterChain fullyAuthenticated | WorkingDaysApiResource.java |
| GET | /fineract-provider/api/v1/workingdays/template | no | no | SecurityFilterChain fullyAuthenticated | WorkingDaysApiResource.java |
| GET | /fineract-provider/api/v1/accounts/{type}/template | no | no | authenticatedUser and validateHasPermissionTo | AccountsApiResource.java |
| GET | /fineract-provider/api/v1/accounts/{type}/{accountId} | no | no | SecurityFilterChain fullyAuthenticated | AccountsApiResource.java |
| GET | /fineract-provider/api/v1/accounts/{type} | no | no | SecurityFilterChain fullyAuthenticated | AccountsApiResource.java |
| POST | /fineract-provider/api/v1/accounts/{type} | yes | yes | authenticatedUser and validateHasPermissionTo | AccountsApiResource.java |
| POST | /fineract-provider/api/v1/accounts/{type}/{accountId} | yes | yes | authenticatedUser and validateHasPermissionTo | AccountsApiResource.java |
| PUT | /fineract-provider/api/v1/accounts/{type}/{accountId} | yes | yes | authenticatedUser and validateHasPermissionTo | AccountsApiResource.java |
| GET | /fineract-provider/api/v1/accounts/{type}/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | AccountsApiResource.java |
| POST | /fineract-provider/api/v1/accounts/{type}/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | AccountsApiResource.java |
| GET | /fineract-provider/api/v1/fieldconfiguration/{entity} | no | no | validateHasReadPermission | EntityFieldConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/calendars/{calendarId} | no | no | validateHasReadPermission | CalendarsApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/calendars | no | no | validateHasReadPermission | CalendarsApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/calendars/template | no | no | validateHasReadPermission | CalendarsApiResource.java |
| POST | /fineract-provider/api/v1/{entityType}/{entityId}/calendars | yes | no | SecurityFilterChain fullyAuthenticated | CalendarsApiResource.java |
| PUT | /fineract-provider/api/v1/{entityType}/{entityId}/calendars/{calendarId} | yes | no | SecurityFilterChain fullyAuthenticated | CalendarsApiResource.java |
| DELETE | /fineract-provider/api/v1/{entityType}/{entityId}/calendars/{calendarId} | yes | no | SecurityFilterChain fullyAuthenticated | CalendarsApiResource.java |
| GET | /fineract-provider/api/v1/client/addresses/template | no | no | validateHasReadPermission | ClientAddressApiResource.java |
| POST | /fineract-provider/api/v1/client/{clientid}/addresses | yes | no | SecurityFilterChain fullyAuthenticated | ClientAddressApiResource.java |
| GET | /fineract-provider/api/v1/client/{clientid}/addresses | no | no | validateHasReadPermission | ClientAddressApiResource.java |
| PUT | /fineract-provider/api/v1/client/{clientid}/addresses | yes | no | SecurityFilterChain fullyAuthenticated | ClientAddressApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/charges | no | no | validateHasReadPermission | ClientChargesApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/charges/template | no | no | validateHasReadPermission | ClientChargesApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/charges/{chargeId} | no | no | validateHasReadPermission | ClientChargesApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/charges | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientChargesApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/charges/{chargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/clients/{clientId}/charges/{chargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientChargesApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/familymembers/{familyMemberId} | no | no | validateHasReadPermission | ClientFamilyMembersApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/familymembers | no | no | validateHasReadPermission | ClientFamilyMembersApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/familymembers/template | no | no | validateHasReadPermission | ClientFamilyMembersApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/familymembers | yes | no | SecurityFilterChain fullyAuthenticated | ClientFamilyMembersApiResource.java |
| PUT | /fineract-provider/api/v1/clients/{clientId}/familymembers/{familyMemberId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientFamilyMembersApiResource.java |
| DELETE | /fineract-provider/api/v1/clients/{clientId}/familymembers/{familyMemberId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientFamilyMembersApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/identifiers | no | no | validateHasReadPermission | ClientIdentifiersApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/identifiers/template | no | no | validateHasReadPermission | ClientIdentifiersApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/identifiers | yes | no | SecurityFilterChain fullyAuthenticated | ClientIdentifiersApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/identifiers/{identifierId} | no | no | validateHasReadPermission | ClientIdentifiersApiResource.java |
| PUT | /fineract-provider/api/v1/clients/{clientId}/identifiers/{identifierId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientIdentifiersApiResource.java |
| DELETE | /fineract-provider/api/v1/clients/{clientId}/identifiers/{identifierId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientIdentifiersApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/transactions | no | no | validateHasReadPermission | ClientTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/transactions/{transactionId} | no | no | validateHasReadPermission | ClientTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{clientExternalId}/transactions | no | no | validateHasReadPermission | ClientTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{clientExternalId}/transactions/{transactionId} | no | no | validateHasReadPermission | ClientTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/clients/external-id/{clientExternalId}/transactions/{transactionId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/transactions/external-id/{transactionExternalId} | no | no | validateHasReadPermission | ClientTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{clientExternalId}/transactions/external-id/{transactionExternalId} | no | no | validateHasReadPermission | ClientTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/transactions/external-id/{transactionExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/clients/external-id/{clientExternalId}/transactions/external-id/{transactionExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/clients/template | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId} | no | no | validateHasReadPermission | ClientsApiResource.java |
| POST | /fineract-provider/api/v1/clients | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| PUT | /fineract-provider/api/v1/clients/{clientId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| DELETE | /fineract-provider/api/v1/clients/{clientId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/accounts | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | ClientsApiResource.java |
| POST | /fineract-provider/api/v1/clients/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/obligeedetails | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/transferproposaldate | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{externalId} | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{externalId}/accounts | no | no | validateHasReadPermission | ClientsApiResource.java |
| PUT | /fineract-provider/api/v1/clients/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| POST | /fineract-provider/api/v1/clients/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| DELETE | /fineract-provider/api/v1/clients/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{externalId}/obligeedetails | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/clients/external-id/{externalId}/transferproposaldate | no | no | validateHasReadPermission | ClientsApiResource.java |
| GET | /fineract-provider/api/v1/internal/client/{clientId}/audit | no | no | SecurityFilterChain fullyAuthenticated | InternalClientInformationApiResource.java |
| POST | /fineract-provider/api/v2/clients/search | yes | no | SecurityFilterChain fullyAuthenticated | ClientSearchV2ApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/collaterals/template | no | no | validateHasReadPermission | CollateralsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/collaterals | no | no | validateHasReadPermission | CollateralsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/collaterals/{collateralId} | no | no | validateHasReadPermission | CollateralsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/collaterals | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CollateralsApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/collaterals/{collateralId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CollateralsApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/collaterals/{collateralId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | CollateralsApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/collaterals | no | no | SecurityFilterChain fullyAuthenticated | ClientCollateralManagementApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/collaterals/{clientCollateralId} | no | no | SecurityFilterChain fullyAuthenticated | ClientCollateralManagementApiResource.java |
| GET | /fineract-provider/api/v1/clients/{clientId}/collaterals/template | no | no | SecurityFilterChain fullyAuthenticated | ClientCollateralManagementApiResource.java |
| POST | /fineract-provider/api/v1/clients/{clientId}/collaterals | yes | no | SecurityFilterChain fullyAuthenticated | ClientCollateralManagementApiResource.java |
| PUT | /fineract-provider/api/v1/clients/{clientId}/collaterals/{collateralId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientCollateralManagementApiResource.java |
| DELETE | /fineract-provider/api/v1/clients/{clientId}/collaterals/{collateralId} | yes | no | SecurityFilterChain fullyAuthenticated | ClientCollateralManagementApiResource.java |
| POST | /fineract-provider/api/v1/collateral-management | yes | no | SecurityFilterChain fullyAuthenticated | CollateralManagementApiResource.java |
| GET | /fineract-provider/api/v1/collateral-management/{collateralId} | no | no | SecurityFilterChain fullyAuthenticated | CollateralManagementApiResource.java |
| GET | /fineract-provider/api/v1/collateral-management | no | no | SecurityFilterChain fullyAuthenticated | CollateralManagementApiResource.java |
| GET | /fineract-provider/api/v1/collateral-management/template | no | no | SecurityFilterChain fullyAuthenticated | CollateralManagementApiResource.java |
| PUT | /fineract-provider/api/v1/collateral-management/{collateralId} | yes | no | SecurityFilterChain fullyAuthenticated | CollateralManagementApiResource.java |
| DELETE | /fineract-provider/api/v1/collateral-management/{collateralId} | yes | no | SecurityFilterChain fullyAuthenticated | CollateralManagementApiResource.java |
| DELETE | /fineract-provider/api/v1/loan-collateral-management/{id} | yes | no | SecurityFilterChain fullyAuthenticated | LoanCollateralManagementApiResource.java |
| GET | /fineract-provider/api/v1/loan-collateral-management/{collateralId} | no | no | SecurityFilterChain fullyAuthenticated | LoanCollateralManagementApiResource.java |
| POST | /fineract-provider/api/v1/collectionsheet | yes | yes | validateHasReadPermission | CollectionSheetApiResource.java |
| GET | /fineract-provider/api/v1/centers/template | no | no | validateHasReadPermission | CentersApiResource.java |
| GET | /fineract-provider/api/v1/centers | no | no | validateHasReadPermission | CentersApiResource.java |
| GET | /fineract-provider/api/v1/centers/{centerId} | no | no | validateHasReadPermission | CentersApiResource.java |
| POST | /fineract-provider/api/v1/centers | yes | no | SecurityFilterChain fullyAuthenticated | CentersApiResource.java |
| PUT | /fineract-provider/api/v1/centers/{centerId} | yes | no | SecurityFilterChain fullyAuthenticated | CentersApiResource.java |
| DELETE | /fineract-provider/api/v1/centers/{centerId} | yes | no | SecurityFilterChain fullyAuthenticated | CentersApiResource.java |
| POST | /fineract-provider/api/v1/centers/{centerId} | yes | no | SecurityFilterChain fullyAuthenticated | CentersApiResource.java |
| GET | /fineract-provider/api/v1/centers/{centerId}/accounts | no | no | validateHasReadPermission | CentersApiResource.java |
| GET | /fineract-provider/api/v1/centers/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | CentersApiResource.java |
| POST | /fineract-provider/api/v1/centers/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | CentersApiResource.java |
| GET | /fineract-provider/api/v1/groups/template | no | no | validateHasReadPermission | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/groups | no | no | validateHasReadPermission | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/groups/{groupId} | no | no | validateHasReadPermission | GroupsApiResource.java |
| POST | /fineract-provider/api/v1/groups | yes | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| POST | /fineract-provider/api/v1/groups/{groupId}/command/unassign_staff | yes | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| PUT | /fineract-provider/api/v1/groups/{groupId} | yes | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| DELETE | /fineract-provider/api/v1/groups/{groupId} | yes | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| POST | /fineract-provider/api/v1/groups/{groupId} | yes | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/groups/{groupId}/accounts | no | no | validateHasReadPermission | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/groups/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| POST | /fineract-provider/api/v1/groups/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/groups/{groupId}/glimaccounts | no | no | validateHasReadPermission | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/groups/{groupId}/gsimaccounts | no | no | validateHasReadPermission | GroupsApiResource.java |
| GET | /fineract-provider/api/v1/grouplevels | no | no | validateHasReadPermission | GroupsLevelApiResource.java |
| GET | /fineract-provider/api/v2/centers | no | no | validateHasReadPermission | CentersV2ApiResource.java |
| GET | /fineract-provider/api/v2/groups | no | no | validateHasReadPermission | GroupsV2ApiResource.java |
| GET | /fineract-provider/api/v1/loans/loanreassignment/template | no | no | validateHasReadPermission | BulkLoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/loanreassignment | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | BulkLoansApiResource.java |
| GET | /fineract-provider/api/v1/internal/loan/{loanId}/audit | no | no | SecurityFilterChain fullyAuthenticated | InternalLoanInformationApiResource.java |
| GET | /fineract-provider/api/v1/internal/loan/{loanId}/transaction/{transactionId}/audit | no | no | SecurityFilterChain fullyAuthenticated | InternalLoanInformationApiResource.java |
| GET | /fineract-provider/api/v1/internal/loan/status/{statusId} | no | no | SecurityFilterChain fullyAuthenticated | InternalLoanInformationApiResource.java |
| GET | /fineract-provider/api/v1/internal/loan/{loanId}/advanced-payment-allocation-rules | no | no | SecurityFilterChain fullyAuthenticated | InternalLoanInformationApiResource.java |
| GET | /fineract-provider/api/v1/internal/loan/maxTransactionDateOfActiveLoan | no | no | SecurityFilterChain fullyAuthenticated | InternalLoanInformationApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/charges | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/charges/template | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/template | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/charges/{loanChargeId} | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/charges/external-id/{loanChargeExternalId} | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/{loanChargeId} | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/external-id/{loanChargeExternalId} | no | no | validateHasReadPermission | LoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/charges | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/charges/{loanChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/charges/external-id/{loanChargeExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/{loanChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/external-id/{loanChargeExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanChargesApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/charges/{loanChargeId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/charges/external-id/{loanChargeExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/{loanChargeId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/external-id/{loanChargeExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/charges/{loanChargeId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/charges/external-id/{loanChargeExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/{loanChargeId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/charges/external-id/{loanChargeExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanChargesApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/disbursements/{disbursementId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanDisbursementDetailApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/disbursements/editDisbursements | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanDisbursementDetailApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/disbursements/{disbursementId} | no | no | validateHasReadPermission | LoanDisbursementDetailApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/transactions/template | no | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/template | no | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/transactions/{transactionId} | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/transactions/external-id/{externalTransactionId} | no | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/{transactionId} | no | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/external-id/{externalTransactionId} | no | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/transactions | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/transactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/transactions/external-id/{externalTransactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/external-id/{externalTransactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoanTransactionsApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/transactions/{transactionId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/{transactionId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/transactions/external-id/{transactionExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/external-id/{transactionExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/transactions/reage-preview | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/reage-preview | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/transactions/reamortization-preview | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/transactions/reamortization-preview | no | no | validateHasReadPermission | LoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/template | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/template | no | no | validateHasReadPermission | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId} | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans | no | no | validateHasReadPermission | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoansApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId} | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId} | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId} | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/glimAccount/{glimId} | no | no | validateHasReadPermission | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/glimAccount/{glimId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/repayments/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/repayments/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/delinquencytags | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/template | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId} | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/external-id/{loanExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/delinquencytags | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/delinquency-actions | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/delinquency-actions | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/{loanId}/delinquency-actions | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| POST | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/delinquency-actions | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/approved-amount | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/approved-amount | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/approved-amount | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/approved-amount | no | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/available-disbursement-amount | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| PUT | /fineract-provider/api/v1/loans/external-id/{loanExternalId}/available-disbursement-amount | yes | no | SecurityFilterChain fullyAuthenticated | LoansApiResource.java |
| GET | /fineract-provider/api/v1/loans/at-date/{loanId} | no | no | SecurityFilterChain fullyAuthenticated | LoansPointInTimeApiResource.java |
| GET | /fineract-provider/api/v1/loans/at-date/external-id/{loanExternalId} | no | no | SecurityFilterChain fullyAuthenticated | LoansPointInTimeApiResource.java |
| POST | /fineract-provider/api/v1/loans/at-date/search | yes | no | SecurityFilterChain fullyAuthenticated | LoansPointInTimeApiResource.java |
| POST | /fineract-provider/api/v1/loans/at-date/search/external-id | yes | no | SecurityFilterChain fullyAuthenticated | LoansPointInTimeApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/meetings/template | no | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/meetings | no | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| GET | /fineract-provider/api/v1/{entityType}/{entityId}/meetings/{meetingId} | no | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| POST | /fineract-provider/api/v1/{entityType}/{entityId}/meetings | yes | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| PUT | /fineract-provider/api/v1/{entityType}/{entityId}/meetings/{meetingId} | yes | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| DELETE | /fineract-provider/api/v1/{entityType}/{entityId}/meetings/{meetingId} | yes | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| POST | /fineract-provider/api/v1/{entityType}/{entityId}/meetings/{meetingId} | yes | no | SecurityFilterChain fullyAuthenticated | MeetingsApiResource.java |
| GET | /fineract-provider/api/v1/{resourceType:.+}/{resourceId}/notes | no | no | SecurityFilterChain fullyAuthenticated | NotesApiResource.java |
| GET | /fineract-provider/api/v1/{resourceType:.+}/{resourceId}/notes/{noteId} | no | no | SecurityFilterChain fullyAuthenticated | NotesApiResource.java |
| POST | /fineract-provider/api/v1/{resourceType:.+}/{resourceId}/notes | yes | no | SecurityFilterChain fullyAuthenticated | NotesApiResource.java |
| PUT | /fineract-provider/api/v1/{resourceType:.+}/{resourceId}/notes/{noteId} | yes | no | SecurityFilterChain fullyAuthenticated | NotesApiResource.java |
| DELETE | /fineract-provider/api/v1/{resourceType:.+}/{resourceId}/notes/{noteId} | yes | no | SecurityFilterChain fullyAuthenticated | NotesApiResource.java |
| GET | /fineract-provider/api/v1/products/{type}/template | no | no | SecurityFilterChain fullyAuthenticated | ProductsApiResource.java |
| GET | /fineract-provider/api/v1/products/{type}/{productId} | no | no | SecurityFilterChain fullyAuthenticated | ProductsApiResource.java |
| GET | /fineract-provider/api/v1/products/{type} | no | no | SecurityFilterChain fullyAuthenticated | ProductsApiResource.java |
| POST | /fineract-provider/api/v1/products/{type} | yes | yes | authenticatedUser and validateHasPermissionTo | ProductsApiResource.java |
| POST | /fineract-provider/api/v1/products/{type}/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | ProductsApiResource.java |
| PUT | /fineract-provider/api/v1/products/{type}/{productId} | yes | yes | authenticatedUser and validateHasPermissionTo | ProductsApiResource.java |
| GET | /fineract-provider/api/v1/rates/{rateId} | no | no | validateHasReadPermission | RateApiResource.java |
| POST | /fineract-provider/api/v1/rates | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RateApiResource.java |
| GET | /fineract-provider/api/v1/rates | no | no | validateHasReadPermission | RateApiResource.java |
| PUT | /fineract-provider/api/v1/rates/{rateId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RateApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/postdatedchecks | no | no | authenticatedUser and validateHasPermissionTo | RepaymentWithPostDatedChecksApiResource.java |
| GET | /fineract-provider/api/v1/loans/{loanId}/postdatedchecks/{installmentId} | no | no | authenticatedUser and validateHasPermissionTo | RepaymentWithPostDatedChecksApiResource.java |
| PUT | /fineract-provider/api/v1/loans/{loanId}/postdatedchecks/{postDatedCheckId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RepaymentWithPostDatedChecksApiResource.java |
| DELETE | /fineract-provider/api/v1/loans/{loanId}/postdatedchecks/{postDatedCheckId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RepaymentWithPostDatedChecksApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/template | no | no | validateHasReadPermission | FixedDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts | no | no | validateHasReadPermission | FixedDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositaccounts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/{accountId} | no | no | validateHasReadPermission | FixedDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/calculate-fd-interest | no | no | SecurityFilterChain fullyAuthenticated | FixedDepositAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/fixeddepositaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositAccountsApiResource.java |
| DELETE | /fineract-provider/api/v1/fixeddepositaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/{accountId}/template | no | no | validateHasReadPermission | FixedDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | FixedDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositaccounts/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | FixedDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/transaction/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | FixedDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositaccounts/transaction/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | FixedDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositproducts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositProductsApiResource.java |
| PUT | /fineract-provider/api/v1/fixeddepositproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositproducts | no | no | validateHasReadPermission | FixedDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositproducts/{productId} | no | no | validateHasReadPermission | FixedDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositproducts/template | no | no | validateHasReadPermission | FixedDepositProductsApiResource.java |
| DELETE | /fineract-provider/api/v1/fixeddepositproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/{recurringDepositAccountId}/transactions/template | no | no | validateHasReadPermission | RecurringDepositAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/{recurringDepositAccountId}/transactions/{transactionId} | no | no | validateHasReadPermission | RecurringDepositAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositaccounts/{recurringDepositAccountId}/transactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositaccounts/{recurringDepositAccountId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/template | no | no | validateHasReadPermission | RecurringDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts | no | no | validateHasReadPermission | RecurringDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositaccounts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/{accountId} | no | no | validateHasReadPermission | RecurringDepositAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/recurringdepositaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositAccountsApiResource.java |
| DELETE | /fineract-provider/api/v1/recurringdepositaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/{accountId}/template | no | no | validateHasReadPermission | RecurringDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | RecurringDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositaccounts/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | RecurringDepositAccountsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositaccounts/transactions/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | RecurringDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositaccounts/transactions/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | RecurringDepositAccountsApiResource.java |
| POST | /fineract-provider/api/v1/recurringdepositproducts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositProductsApiResource.java |
| PUT | /fineract-provider/api/v1/recurringdepositproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositproducts | no | no | validateHasReadPermission | RecurringDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositproducts/{productId} | no | no | validateHasReadPermission | RecurringDepositProductsApiResource.java |
| GET | /fineract-provider/api/v1/recurringdepositproducts/template | no | no | validateHasReadPermission | RecurringDepositProductsApiResource.java |
| DELETE | /fineract-provider/api/v1/recurringdepositproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RecurringDepositProductsApiResource.java |
| GET | /fineract-provider/api/v2/fixeddepositaccounts | no | no | validateHasReadPermission | FixedDepositAccountsV2ApiResource.java |
| GET | /fineract-provider/api/v2/recurringdepositaccounts | no | no | validateHasReadPermission | RecurringDepositAccountsV2ApiResource.java |
| GET | /fineract-provider/api/v1/search/template | no | no | SecurityFilterChain fullyAuthenticated | SearchApiResource.java |
| GET | /fineract-provider/api/v1/search | no | no | SecurityFilterChain fullyAuthenticated | SearchApiResource.java |
| POST | /fineract-provider/api/v1/search/advance | yes | no | SecurityFilterChain fullyAuthenticated | SearchApiResource.java |
| GET | /fineract-provider/api/v1/shareproduct/{productId}/dividend | no | no | validateHasReadPermission | ShareDividendApiResource.java |
| GET | /fineract-provider/api/v1/shareproduct/{productId}/dividend/{dividendId} | no | no | validateHasReadPermission | ShareDividendApiResource.java |
| POST | /fineract-provider/api/v1/shareproduct/{productId}/dividend | yes | yes | authenticatedUser and validateHasPermissionTo | ShareDividendApiResource.java |
| PUT | /fineract-provider/api/v1/shareproduct/{productId}/dividend/{dividendId} | yes | yes | authenticatedUser and validateHasPermissionTo | ShareDividendApiResource.java |
| DELETE | /fineract-provider/api/v1/shareproduct/{productId}/dividend/{dividendId} | yes | yes | authenticatedUser and validateHasPermissionTo | ShareDividendApiResource.java |
| GET | /fineract-provider/api/v1/surveys/{surveyId}/lookuptables | no | yes | authenticatedUser and validateHasPermissionTo | LookupTableApiResource.java |
| GET | /fineract-provider/api/v1/surveys/{surveyId}/lookuptables/{key} | no | yes | authenticatedUser and validateHasPermissionTo | LookupTableApiResource.java |
| POST | /fineract-provider/api/v1/surveys/{surveyId}/lookuptables | yes | yes | authenticatedUser and validateHasPermissionTo | LookupTableApiResource.java |
| GET | /fineract-provider/api/v1/surveys/scorecards/{surveyId} | no | yes | authenticatedUser and validateHasPermissionTo | ScorecardApiResource.java |
| POST | /fineract-provider/api/v1/surveys/scorecards/{surveyId} | yes | yes | authenticatedUser and validateHasPermissionTo | ScorecardApiResource.java |
| GET | /fineract-provider/api/v1/surveys/scorecards/{surveyId}/clients/{clientId} | no | yes | authenticatedUser and validateHasPermissionTo | ScorecardApiResource.java |
| GET | /fineract-provider/api/v1/surveys/scorecards/clients/{clientId} | no | yes | authenticatedUser and validateHasPermissionTo | ScorecardApiResource.java |
| GET | /fineract-provider/api/v1/surveys | no | yes | authenticatedUser and validateHasPermissionTo | SpmApiResource.java |
| GET | /fineract-provider/api/v1/surveys/{id} | no | yes | authenticatedUser and validateHasPermissionTo | SpmApiResource.java |
| POST | /fineract-provider/api/v1/surveys | yes | yes | authenticatedUser and validateHasPermissionTo | SpmApiResource.java |
| PUT | /fineract-provider/api/v1/surveys/{id} | yes | yes | authenticatedUser and validateHasPermissionTo | SpmApiResource.java |
| POST | /fineract-provider/api/v1/surveys/{id} | yes | yes | authenticatedUser and validateHasPermissionTo | SpmApiResource.java |
| GET | /fineract-provider/api/v1/templates | no | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| GET | /fineract-provider/api/v1/templates/{templateId} | no | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| GET | /fineract-provider/api/v1/templates/{templateId}/template | no | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| POST | /fineract-provider/api/v1/templates | yes | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| PUT | /fineract-provider/api/v1/templates/{templateId} | yes | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| DELETE | /fineract-provider/api/v1/templates/{templateId} | yes | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| POST | /fineract-provider/api/v1/templates/{templateId} | yes | no | SecurityFilterChain fullyAuthenticated | TemplatesApiResource.java |
| POST | /fineract-provider/api/v1/password/forgot | yes | no | SecurityFilterChain fullyAuthenticated | ForgotPasswordApiResource.java |
| GET | /fineract-provider/api | no | no | validateHasReadPermission | PasswordPreferencesApiResource.java |
| PUT | /fineract-provider/api | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | PasswordPreferencesApiResource.java |
| GET | /fineract-provider/api/template | no | no | validateHasReadPermission | PasswordPreferencesApiResource.java |
| GET | /fineract-provider/api/v1/permissions | no | no | validateHasReadPermission | PermissionsApiResource.java |
| PUT | /fineract-provider/api/v1/permissions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | PermissionsApiResource.java |
| GET | /fineract-provider/api/v1/roles | no | no | validateHasReadPermission | RolesApiResource.java |
| POST | /fineract-provider/api/v1/roles | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RolesApiResource.java |
| GET | /fineract-provider/api/v1/roles/{roleId} | no | no | validateHasReadPermission | RolesApiResource.java |
| POST | /fineract-provider/api/v1/roles/{roleId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RolesApiResource.java |
| PUT | /fineract-provider/api/v1/roles/{roleId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RolesApiResource.java |
| GET | /fineract-provider/api/v1/roles/{roleId}/permissions | no | no | validateHasReadPermission | RolesApiResource.java |
| PUT | /fineract-provider/api/v1/roles/{roleId}/permissions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RolesApiResource.java |
| DELETE | /fineract-provider/api/v1/roles/{roleId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | RolesApiResource.java |
| GET | /fineract-provider/api/v1/users | no | no | validateHasReadPermission | UsersApiResource.java |
| GET | /fineract-provider/api/v1/users/{userId} | no | no | validateHasReadPermission | UsersApiResource.java |
| GET | /fineract-provider/api/v1/users/template | no | no | validateHasReadPermission | UsersApiResource.java |
| POST | /fineract-provider/api/v1/users | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | UsersApiResource.java |
| PUT | /fineract-provider/api/v1/users/{userId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | UsersApiResource.java |
| POST | /fineract-provider/api/v1/users/{userId}/pwd | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | UsersApiResource.java |
| DELETE | /fineract-provider/api/v1/users/{userId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | UsersApiResource.java |
| GET | /fineract-provider/api/v1/users/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | UsersApiResource.java |
| POST | /fineract-provider/api/v1/users/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | UsersApiResource.java |
| POST | /fineract-provider/api/v1/floatingrates | yes | no | SecurityFilterChain fullyAuthenticated | FloatingRatesApiResource.java |
| GET | /fineract-provider/api/v1/floatingrates | no | no | SecurityFilterChain fullyAuthenticated | FloatingRatesApiResource.java |
| GET | /fineract-provider/api/v1/floatingrates/{floatingRateId} | no | no | SecurityFilterChain fullyAuthenticated | FloatingRatesApiResource.java |
| PUT | /fineract-provider/api/v1/floatingrates/{floatingRateId} | yes | no | SecurityFilterChain fullyAuthenticated | FloatingRatesApiResource.java |
| GET | /fineract-provider/api/v1/interestratecharts/{chartId}/chartslabs/template | no | no | SecurityFilterChain fullyAuthenticated | InterestRateChartSlabsApiResource.java |
| GET | /fineract-provider/api/v1/interestratecharts/{chartId}/chartslabs | no | no | SecurityFilterChain fullyAuthenticated | InterestRateChartSlabsApiResource.java |
| GET | /fineract-provider/api/v1/interestratecharts/{chartId}/chartslabs/{chartSlabId} | no | no | SecurityFilterChain fullyAuthenticated | InterestRateChartSlabsApiResource.java |
| POST | /fineract-provider/api/v1/interestratecharts/{chartId}/chartslabs | yes | no | SecurityFilterChain fullyAuthenticated | InterestRateChartSlabsApiResource.java |
| PUT | /fineract-provider/api/v1/interestratecharts/{chartId}/chartslabs/{chartSlabId} | yes | no | SecurityFilterChain fullyAuthenticated | InterestRateChartSlabsApiResource.java |
| DELETE | /fineract-provider/api/v1/interestratecharts/{chartId}/chartslabs/{chartSlabId} | yes | no | SecurityFilterChain fullyAuthenticated | InterestRateChartSlabsApiResource.java |
| GET | /fineract-provider/api/v1/interestratecharts/template | no | no | SecurityFilterChain fullyAuthenticated | InterestRateChartsApiResource.java |
| GET | /fineract-provider/api/v1/interestratecharts | no | no | SecurityFilterChain fullyAuthenticated | InterestRateChartsApiResource.java |
| GET | /fineract-provider/api/v1/interestratecharts/{chartId} | no | no | SecurityFilterChain fullyAuthenticated | InterestRateChartsApiResource.java |
| POST | /fineract-provider/api/v1/interestratecharts | yes | no | SecurityFilterChain fullyAuthenticated | InterestRateChartsApiResource.java |
| PUT | /fineract-provider/api/v1/interestratecharts/{chartId} | yes | no | SecurityFilterChain fullyAuthenticated | InterestRateChartsApiResource.java |
| DELETE | /fineract-provider/api/v1/interestratecharts/{chartId} | yes | no | SecurityFilterChain fullyAuthenticated | InterestRateChartsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsId}/onholdtransactions | no | no | validateHasReadPermission | DepositAccountOnHoldFundTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/{fixedDepositAccountId}/transactions/template | no | no | validateHasReadPermission | FixedDepositAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/{fixedDepositAccountId}/transactions | no | no | validateHasReadPermission | FixedDepositAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/fixeddepositaccounts/{fixedDepositAccountId}/transactions/{transactionId} | no | no | validateHasReadPermission | FixedDepositAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositaccounts/{fixedDepositAccountId}/transactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/fixeddepositaccounts/{fixedDepositAccountId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | FixedDepositAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/internal/savingsaccounts/status/{statusId} | no | no | SecurityFilterChain fullyAuthenticated | InternalSavingsAccountInformationApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges | no | no | validateHasReadPermission | SavingsAccountChargesApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges/template | no | no | validateHasReadPermission | SavingsAccountChargesApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges/{savingsAccountChargeId} | no | no | validateHasReadPermission | SavingsAccountChargesApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountChargesApiResource.java |
| PUT | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges/{savingsAccountChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountChargesApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges/{savingsAccountChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountChargesApiResource.java |
| DELETE | /fineract-provider/api/v1/savingsaccounts/{savingsAccountId}/charges/{savingsAccountChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountChargesApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/template | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/template | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/{transactionId} | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/{transactionId} | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/external-id/{transactionExternalId} | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/external-id/{transactionExternalId} | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/search | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/search | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/query | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/query | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/{transactionId} | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/{transactionId} | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{savingsId}/transactions/external-id/{transactionExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/external-id/{savingsExternalId}/transactions/external-id/{transactionExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/template | no | no | validateHasReadPermission | SavingsAccountsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts | no | no | validateHasReadPermission | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/gsim | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/{accountId} | no | no | validateHasReadPermission | SavingsAccountsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/external-id/{externalId} | no | no | validateHasReadPermission | SavingsAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/savingsaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/savingsaccounts/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| PUT | /fineract-provider/api/v1/savingsaccounts/gsim/{parentAccountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/gsimcommands/{parentAccountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/{accountId} | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/external-id/{externalId} | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountsApiResource.java |
| DELETE | /fineract-provider/api/v1/savingsaccounts/{accountId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| DELETE | /fineract-provider/api/v1/savingsaccounts/external-id/{externalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsAccountsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountsApiResource.java |
| GET | /fineract-provider/api/v1/savingsaccounts/transactions/downloadtemplate | no | no | SecurityFilterChain fullyAuthenticated | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsaccounts/transactions/uploadtemplate | yes | no | SecurityFilterChain fullyAuthenticated | SavingsAccountsApiResource.java |
| POST | /fineract-provider/api/v1/savingsproducts | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsProductsApiResource.java |
| PUT | /fineract-provider/api/v1/savingsproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsProductsApiResource.java |
| GET | /fineract-provider/api/v1/savingsproducts | no | no | validateHasReadPermission | SavingsProductsApiResource.java |
| GET | /fineract-provider/api/v1/savingsproducts/{productId} | no | no | validateHasReadPermission | SavingsProductsApiResource.java |
| GET | /fineract-provider/api/v1/savingsproducts/template | no | no | validateHasReadPermission | SavingsProductsApiResource.java |
| DELETE | /fineract-provider/api/v1/savingsproducts/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | SavingsProductsApiResource.java |
| POST | /fineract-provider/api/v1/authentication | yes | no | SecurityFilterChain fullyAuthenticated | AuthenticationApiResource.java |
| GET | /fineract-provider/api/v1/tenants/{tenantId}/oidc-config | no | no | authenticatedUser and validateHasPermissionTo | TenantOidcConfigApiResource.java |
| POST | /fineract-provider/api/v1/tenants/{tenantId}/oidc-config | yes | no | authenticatedUser and validateHasPermissionTo | TenantOidcConfigApiResource.java |
| PUT | /fineract-provider/api/v1/tenants/{tenantId}/oidc-config | yes | no | authenticatedUser and validateHasPermissionTo | TenantOidcConfigApiResource.java |
| DELETE | /fineract-provider/api/v1/tenants/{tenantId}/oidc-config | yes | no | authenticatedUser and validateHasPermissionTo | TenantOidcConfigApiResource.java |
| GET | /fineract-provider/api/v1/twofactor | no | no | authenticatedUser and validateHasPermissionTo | TwoFactorApiResource.java |
| POST | /fineract-provider/api/v1/twofactor | yes | no | authenticatedUser and validateHasPermissionTo | TwoFactorApiResource.java |
| POST | /fineract-provider/api/v1/twofactor | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TwoFactorApiResource.java |
| GET | /fineract-provider/api/v1/twofactor/configure | no | no | validateHasReadPermission | TwoFactorConfigurationApiResource.java |
| PUT | /fineract-provider/api/v1/twofactor/configure | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TwoFactorConfigurationApiResource.java |
| GET | /fineract-provider/api/v1/userdetails | no | no | SecurityFilterChain fullyAuthenticated | UserDetailsApiResource.java |
| GET | /fineract-provider/api/v1/taxes/component | no | no | validateHasReadPermission | TaxComponentApiResource.java |
| GET | /fineract-provider/api/v1/taxes/component/{taxComponentId} | no | no | validateHasReadPermission | TaxComponentApiResource.java |
| GET | /fineract-provider/api/v1/taxes/component/template | no | no | validateHasReadPermission | TaxComponentApiResource.java |
| POST | /fineract-provider/api/v1/taxes/component | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TaxComponentApiResource.java |
| PUT | /fineract-provider/api/v1/taxes/component/{taxComponentId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TaxComponentApiResource.java |
| GET | /fineract-provider/api/v1/taxes/group | no | no | validateHasReadPermission | TaxGroupApiResource.java |
| GET | /fineract-provider/api/v1/taxes/group/{taxGroupId} | no | no | validateHasReadPermission | TaxGroupApiResource.java |
| GET | /fineract-provider/api/v1/taxes/group/template | no | no | validateHasReadPermission | TaxGroupApiResource.java |
| POST | /fineract-provider/api/v1/taxes/group | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TaxGroupApiResource.java |
| PUT | /fineract-provider/api/v1/taxes/group/{taxGroupId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | TaxGroupApiResource.java |
| POST | /fineract-provider/api/v1/internal/working-capital-loans/{loanId}/place-lock/{lockOwner} | yes | no | SecurityFilterChain fullyAuthenticated | InternalWorkingCapitalAccountLockApiResource.java |
| POST | /fineract-provider/api/v1/internal/working-capital-loans/internal/lastCobRun | yes | no | SecurityFilterChain fullyAuthenticated | InternalWorkingCapitalLoanCOBApiResource.java |
| DELETE | /fineract-provider/api/v1/internal/working-capital-loans/internal/lastCobRun | yes | no | SecurityFilterChain fullyAuthenticated | InternalWorkingCapitalLoanCOBApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/oldest-cob-closed | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanCOBCatchUpApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/catch-up | yes | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanCOBCatchUpApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/is-catch-up-running | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanCOBCatchUpApiResource.java |
| POST | /fineract-provider/api/v1/internal/working-capital-loans/{loanId}/amortization-schedule | yes | no | SecurityFilterChain fullyAuthenticated | InternalWorkingCapitalLoanApiResource.java |
| POST | /fineract-provider/api/v1/internal/working-capital-loans/{loanId}/activate | yes | yes | SecurityFilterChain fullyAuthenticated | InternalWorkingCapitalLoanApiResource.java |
| POST | /fineract-provider/api/v1/internal/working-capital-loans/{loanId}/generate-next-delinquency-period | yes | yes | SecurityFilterChain fullyAuthenticated | InternalWorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/amortization-schedule | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanAmortizationScheduleApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/template | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId} | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId} | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/{loanId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/{loanId}/mark-as-fraud | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/mark-as-fraud | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loans/{loanId} | yes | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId} | yes | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/delinquencyrangetags | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{externalId}/delinquencyrangetags | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/{loanId}/discount | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/discount | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/{loanId}/payment-rate | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/payment-rate | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/rate-changes | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/rate-changes | no | no | validateHasReadPermission | WorkingCapitalLoanApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/breach-actions | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalLoanBreachActionApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/breach-actions | yes | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanBreachActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/breach-actions | no | no | validateHasReadPermission | WorkingCapitalLoanBreachActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/breach-actions | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanBreachActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/breach-schedule | no | no | validateHasReadPermission | WorkingCapitalLoanBreachScheduleApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges/template | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges/template | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges/{loanChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges/external-id/{loanChargeExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges/{loanChargeId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges/external-id/{loanChargeExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges/{loanChargeId} | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/charges/external-id/{loanChargeExternalId} | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges/{loanChargeId} | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/charges/external-id/{loanChargeExternalId} | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanChargesApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/delinquency-actions | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalLoanDelinquencyActionApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/delinquency-actions | yes | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanDelinquencyActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/delinquency-actions | no | no | validateHasReadPermission | WorkingCapitalLoanDelinquencyActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/delinquency-actions | no | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanDelinquencyActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/delinquency-range-schedule | no | no | validateHasReadPermission | WorkingCapitalLoanDelinquencyRangeScheduleApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/near-breach-actions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanNearBreachActionApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/near-breach-actions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanNearBreachActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/near-breach-actions | no | no | validateHasReadPermission | WorkingCapitalLoanNearBreachActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/near-breach-actions | no | no | validateHasReadPermission | WorkingCapitalLoanNearBreachActionApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions/{transactionId} | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions/external-id/{externalTransactionId} | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions/{transactionId} | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions/external-id/{externalTransactionId} | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/template | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions/external-id/{transactionExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/{loanId}/transactions/template | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions/template | no | no | validateHasReadPermission | WorkingCapitalLoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions/{transactionId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanTransactionsApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loans/external-id/{loanExternalId}/transactions/external-id/{transactionExternalId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanTransactionsApiResource.java |
| GET | /fineract-provider/api/v1/working-capital/breach/template | no | no | validateHasReadPermission | WorkingCapitalBreachApiResource.java |
| GET | /fineract-provider/api/v1/working-capital/breach/breaches | no | no | validateHasReadPermission | WorkingCapitalBreachApiResource.java |
| GET | /fineract-provider/api/v1/working-capital/breach/breaches/{breachId} | no | no | validateHasReadPermission | WorkingCapitalBreachApiResource.java |
| POST | /fineract-provider/api/v1/working-capital/breach/breaches | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalBreachApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital/breach/breaches/{breachId} | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalBreachApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital/breach/breaches/{breachId} | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalBreachApiResource.java |
| GET | /fineract-provider/api/v1/working-capital/near-breach | no | no | validateHasReadPermission | WorkingCapitalNearBreachApiResource.java |
| GET | /fineract-provider/api/v1/working-capital/near-breach/{breachId} | no | no | validateHasReadPermission | WorkingCapitalNearBreachApiResource.java |
| POST | /fineract-provider/api/v1/working-capital/near-breach | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalNearBreachApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital/near-breach/{breachId} | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalNearBreachApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital/near-breach/{breachId} | yes | yes | authenticatedUser and validateHasPermissionTo | WorkingCapitalNearBreachApiResource.java |
| POST | /fineract-provider/api/v1/working-capital-loan-products | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanProductApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loan-products | no | no | validateHasReadPermission | WorkingCapitalLoanProductApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loan-products/template | no | no | validateHasReadPermission | WorkingCapitalLoanProductApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loan-products/{productId} | no | no | validateHasReadPermission | WorkingCapitalLoanProductApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loan-products/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanProductApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loan-products/{productId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanProductApiResource.java |
| DELETE | /fineract-provider/api/v1/working-capital-loan-products/external-id/{externalProductId} | yes | yes | logCommandSource: authenticatedUser(wrapper) then validateHasPermissionTo | WorkingCapitalLoanProductApiResource.java |
| GET | /fineract-provider/api/v1/working-capital-loan-products/external-id/{externalProductId} | no | no | validateHasReadPermission | WorkingCapitalLoanProductApiResource.java |
| PUT | /fineract-provider/api/v1/working-capital-loan-products/external-id/{externalProductId} | yes | no | SecurityFilterChain fullyAuthenticated | WorkingCapitalLoanProductApiResource.java |
