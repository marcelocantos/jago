// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package boundary;

import jakarta.persistence.Cache;
import jakarta.persistence.Cacheable;
import jakarta.persistence.Entity;
import jakarta.persistence.EntityListeners;
import jakarta.persistence.EntityManager;
import jakarta.persistence.Id;
import jakarta.persistence.PersistenceContext;
import jakarta.persistence.PostLoad;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Service;

@Service
public class JpaBoundary {
    @PersistenceContext EntityManager em;
    public boolean injected() { return em != null; }
    public Object find(long id) { return em.find(Row.class, id); }
    public boolean cached(Cache cache, long id) { return cache.contains(Row.class, id); }
    public long count(JpaRepository<Row,Long> repository) { return repository.count(); }

    @Entity @Cacheable @EntityListeners(Listener.class)
    public static class Row {
        @Id long id;
    }
    public static class Listener {
        @PostLoad public void loaded(Row row) { }
    }
}
