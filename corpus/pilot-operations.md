# Pilot operations

spring-petclinic-rest, pinned at `476026ae8bc519b197bc70d55f936b3c6449972d`. The corpus is not frozen. The clerk chose the three operations below. They were not executed. The server was stopped after the ready check.

Context path `/petclinic/`. The REST paths below include that prefix. The OpenAPI document's server URL is `http://localhost:9966/petclinic/api`.

The boot that this list belongs to used profiles `postgres` and `jdbc`, with `petclinic.security.enable=true`. Profile `jdbc` selects `JdbcOwnerRepositoryImpl` and the other `repository.jdbc` classes. `ClinicServiceImpl.saveOwner` and `saveVisit` are `org.springframework.transaction.annotation.Transactional` and call those repositories.

## Access rule on every request

`BasicAuthenticationConfig` applies when `petclinic.security.enable=true`. Its `SecurityFilterChain` disables CSRF and requires `anyRequest().authenticated()` with HTTP Basic. The seeded user is `admin` / `admin`, with roles `ROLE_OWNER_ADMIN`, `ROLE_VET_ADMIN`, and `ROLE_ADMIN` (`src/main/resources/db/postgres/data.sql`; the password hash is bcrypt at this pin). Each handler below also has a method rule. Both have to pass.

`GET /petclinic/actuator/health` is not in the table. Unauthenticated it returned 401. As `admin` it returned 200 with status UP.

## How to read the table

`writes` is yes for POST, PUT, and DELETE. Those handlers call a `@Transactional` method on `ClinicServiceImpl` or `UserServiceImpl` that saves or deletes through the repository.

`transactional` is yes when that service method is annotated `org.springframework.transaction.annotation.Transactional`, including `readOnly = true`. `JdbcOwnerRepositoryImpl.delete` and `OwnerRestControllerV1.deleteOwner` also carry `jakarta.transaction.Transactional`. That is the JTA annotation. The Spring boundary named here is the service method.

`GET /oops` is in the OpenAPI document (`operationId` `failingRequest`) and has no Java handler under `src/main`.

## Operations for T10

1. JDBC write. `POST /petclinic/api/owners` as `admin`, JSON body `{"firstName":"George","lastName":"Franklin","address":"110 W. Liberty St.","city":"Madison","telephone":"6085551023"}`. Handler `OwnerRestControllerV1.addOwner` (`@PreAuthorize("hasRole(@roles.OWNER_ADMIN)")`). `ClinicServiceImpl.saveOwner` is `@Transactional` and, on profile `jdbc`, `JdbcOwnerRepositoryImpl.save` inserts with `SimpleJdbcInsert` into `owners`. Expect 201.

2. Rollback. `POST /petclinic/api/owners/1/pets/999999/visits` as `admin`, JSON body `{"date":"2013-01-01","description":"rabies shot"}`. Handler `OwnerRestControllerV1.addVisitToOwner`. It does not check that the pet exists. `ClinicServiceImpl.saveVisit` is `@Transactional`. `JdbcVisitRepositoryImpl.save` inserts into `visits` with `pet_id` 999999. That column references `pets(id)`. The insert fails and Spring rolls the transaction back.

3. Denied. `GET /petclinic/api/owners` with no `Authorization` header. `SecurityFilterChain` `anyRequest().authenticated()` rejects it. Expect 401.

## Endpoints

| Method | Path | Writes | Transactional | Access rule |
| --- | --- | --- | --- | --- |
| GET | /petclinic/api/oops | no | no handler | no handler in src/main |
| POST | /petclinic/api/owners | yes | yes | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/owners | no | yes, read-only | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/v2/owners | no | yes, read-only | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/owners/{ownerId} | no | yes, read-only | authenticated; OWNER_ADMIN |
| PUT | /petclinic/api/owners/{ownerId} | yes | yes | authenticated; OWNER_ADMIN |
| DELETE | /petclinic/api/owners/{ownerId} | yes | yes | authenticated; OWNER_ADMIN |
| POST | /petclinic/api/owners/{ownerId}/pets | yes | yes | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/owners/{ownerId}/pets/{petId} | no | yes, read-only | authenticated; OWNER_ADMIN |
| PUT | /petclinic/api/owners/{ownerId}/pets/{petId} | yes | yes | authenticated; OWNER_ADMIN |
| POST | /petclinic/api/owners/{ownerId}/pets/{petId}/visits | yes | yes | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/pettypes | no | yes, read-only | authenticated; OWNER_ADMIN or VET_ADMIN |
| POST | /petclinic/api/pettypes | yes | yes | authenticated; VET_ADMIN |
| GET | /petclinic/api/pettypes/{petTypeId} | no | yes, read-only | authenticated; OWNER_ADMIN or VET_ADMIN |
| PUT | /petclinic/api/pettypes/{petTypeId} | yes | yes | authenticated; VET_ADMIN |
| DELETE | /petclinic/api/pettypes/{petTypeId} | yes | yes | authenticated; VET_ADMIN |
| GET | /petclinic/api/pets | no | yes, read-only | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/v2/pets | no | yes, read-only | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/pets/{petId} | no | yes, read-only | authenticated; OWNER_ADMIN |
| PUT | /petclinic/api/pets/{petId} | yes | yes | authenticated; OWNER_ADMIN |
| DELETE | /petclinic/api/pets/{petId} | yes | yes | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/visits | no | yes, read-only | authenticated; OWNER_ADMIN |
| POST | /petclinic/api/visits | yes | yes | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/visits/{visitId} | no | yes, read-only | authenticated; OWNER_ADMIN |
| PUT | /petclinic/api/visits/{visitId} | yes | yes | authenticated; OWNER_ADMIN |
| DELETE | /petclinic/api/visits/{visitId} | yes | yes | authenticated; OWNER_ADMIN |
| GET | /petclinic/api/specialties | no | yes, read-only | authenticated; VET_ADMIN |
| POST | /petclinic/api/specialties | yes | yes | authenticated; VET_ADMIN |
| GET | /petclinic/api/specialties/{specialtyId} | no | yes, read-only | authenticated; VET_ADMIN |
| PUT | /petclinic/api/specialties/{specialtyId} | yes | yes | authenticated; VET_ADMIN |
| DELETE | /petclinic/api/specialties/{specialtyId} | yes | yes | authenticated; VET_ADMIN |
| GET | /petclinic/api/vets | no | yes, read-only | authenticated; VET_ADMIN |
| POST | /petclinic/api/vets | yes | yes | authenticated; VET_ADMIN |
| GET | /petclinic/api/vets/{vetId} | no | yes, read-only | authenticated; VET_ADMIN |
| PUT | /petclinic/api/vets/{vetId} | yes | yes | authenticated; VET_ADMIN |
| DELETE | /petclinic/api/vets/{vetId} | yes | yes | authenticated; VET_ADMIN |
| POST | /petclinic/api/users | yes | yes | authenticated; ADMIN |
