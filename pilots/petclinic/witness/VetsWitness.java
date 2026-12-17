// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Set;
import java.util.TreeMap;

import jakarta.persistence.EntityManagerFactory;
import org.hibernate.engine.spi.SessionFactoryImplementor;
import org.hibernate.persister.collection.AbstractCollectionPersister;
import org.hibernate.persister.entity.AbstractEntityPersister;
import org.springframework.boot.SpringApplication;
import org.springframework.cache.interceptor.CacheableOperation;
import org.springframework.cache.interceptor.CacheOperationSource;
import org.springframework.data.repository.support.Repositories;
import org.springframework.samples.petclinic.PetClinicApplication;
import org.springframework.samples.petclinic.vet.Specialty;
import org.springframework.samples.petclinic.vet.Vet;
import org.springframework.samples.petclinic.vet.VetRepository;
import org.springframework.transaction.interceptor.TransactionAttributeSource;
import tools.jackson.databind.ObjectMapper;

// This build-time witness never calls the repository or HTTP handler.
public class VetsWitness {
    static String single(String[] names) {
        if (names.length != 1) throw new IllegalStateException("expected a single column");
        return names[0];
    }

    public static void main(String[] args) throws Exception {
        try (var ctx = SpringApplication.run(PetClinicApplication.class, args)) {
            var info = new Repositories(ctx).getRequiredRepositoryInformation(Vet.class);
            var method = VetRepository.class.getMethod("findAll");
            var target = info.getRepositoryBaseClass();
            var tx = ctx.getBean(TransactionAttributeSource.class).getTransactionAttribute(method, target);
            var caches = ctx.getBean(CacheOperationSource.class).getCacheOperations(method, VetRepository.class);
            if (info.getRepositoryInterface() != VetRepository.class || info.getIdType() != Integer.class
                    || !info.isBaseClassMethod(method) || info.isCustomMethod(method)
                    || tx == null || !tx.isReadOnly() || tx.getPropagationBehavior() != 0
                    || caches == null || caches.size() != 1
                    || !(caches.iterator().next() instanceof CacheableOperation cache)
                    || !cache.getCacheNames().equals(Set.of("vets")) || !cache.getKey().isEmpty()
                    || !cache.getCondition().isEmpty() || !cache.getUnless().isEmpty() || cache.isSync()
                    || !"false".equals(ctx.getEnvironment().getProperty("spring.jpa.open-in-view"))) {
                throw new IllegalStateException("unsupported VetRepository.findAll() or advice");
            }
            var factory = ctx.getBean(EntityManagerFactory.class).unwrap(SessionFactoryImplementor.class);
            var mappings = factory.getMappingMetamodel();
            var vet = (AbstractEntityPersister) mappings.getEntityDescriptor(Vet.class);
            var specialty = (AbstractEntityPersister) mappings.getEntityDescriptor(Specialty.class);
            var link = (AbstractCollectionPersister) mappings.getCollectionDescriptor(vet.getEntityName() + ".specialties");
            if (link.isLazy() || !link.isManyToMany() || link.isInverse()
                    || !factory.getJdbcServices().getDialect().getClass().getName().equals("org.hibernate.dialect.PostgreSQLDialect")) {
                throw new IllegalStateException("expected eager owning many-to-many on PostgreSQL");
            }
            var facts = new TreeMap<String, Object>();
            facts.put("rootAlias", vet.getSqlAliasStem());
            facts.put("roleAlias", link.getAttributeMapping().getSqlAliasStem());
            facts.put("root", vet.getRootTableName());
            facts.put("rootID", single(vet.getIdentifierColumnNames()));
            facts.put("first", single(vet.getPropertyColumnNames("firstName")));
            facts.put("last", single(vet.getPropertyColumnNames("lastName")));
            facts.put("child", specialty.getRootTableName());
            facts.put("childID", single(specialty.getIdentifierColumnNames()));
            facts.put("name", single(specialty.getPropertyColumnNames("name")));
            facts.put("link", link.getTableName());
            facts.put("ownerKey", single(link.getKeyColumnNames()));
            facts.put("elementKey", single(link.getElementColumnNames()));
            facts.put("batch", link.getBatchSize());
            Files.writeString(Path.of("mapping.json"), new ObjectMapper().writeValueAsString(facts));
        }
    }
}
