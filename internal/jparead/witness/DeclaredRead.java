// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0


import java.lang.reflect.Method;
import org.hibernate.engine.spi.SessionFactoryImplementor;
import org.hibernate.query.SortDirection;
import org.hibernate.query.sqm.ComparisonOperator;
import org.hibernate.query.sqm.tree.domain.SqmBasicValuedSimplePath;
import org.hibernate.query.sqm.tree.expression.SqmNamedParameter;
import org.hibernate.query.sqm.tree.from.SqmRoot;
import org.hibernate.query.sqm.tree.predicate.SqmComparisonPredicate;
import org.hibernate.query.sqm.tree.select.SqmQuerySpec;
import org.hibernate.query.sqm.tree.select.SqmSelectStatement;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.QueryRewriter;
import org.springframework.data.repository.query.Param;

// Extract paths from the Hibernate semantic tree. No JPQL text or SQL
// supplied by the application is interpolated into a generated statement.
record DeclaredRead(String predicate,String order,boolean descending) {
    static String scalar(Object expression,SqmRoot<?> root) {
        ReadWitness.require(expression instanceof SqmBasicValuedSimplePath<?> path
            && path.getLhs()==root && path.getJavaType()==String.class,"JPQL requires a direct text attribute");
        return ((SqmBasicValuedSimplePath<?>)expression).getReferencedPathSource().getPathName();
    }

    static DeclaredRead resolve(SessionFactoryImplementor factory,Method method,Class<?> domain) {
        var query=method.getAnnotation(Query.class);
        var parameter=method.getParameters()[0].getAnnotation(Param.class);
        ReadWitness.require(query!=null && !query.nativeQuery() && query.name().isEmpty()
            && query.countQuery().isEmpty() && query.countProjection().isEmpty() && query.countName().isEmpty()
            && query.queryRewriter()==QueryRewriter.IdentityQueryRewriter.class
            && parameter!=null && query.value().matches("[a-zA-Z0-9_:.=\\s]+"),
            "unsupported selected query SimpleJpaQuery: expected plain JPQL with one named parameter");
        var statement=factory.getQueryEngine().getHqlTranslator().translate(query.value(),domain);
        ReadWitness.require(statement instanceof SqmSelectStatement<?> select
            && select.getQueryPart() instanceof SqmQuerySpec<?> && select.getCteStatements().isEmpty(),
            "JPQL requires a single select");
        var spec=((SqmSelectStatement<?>)statement).getQuerySpec();
        ReadWitness.require(spec.getRootList().size()==1 && !spec.isDistinct()
            && spec.getGroupByClauseExpressions().isEmpty() && spec.getHavingClausePredicate()==null
            && spec.getFetchExpression()==null && spec.getOffsetExpression()==null,
            "unsupported JPQL grouping, distinct, offset or limit");
        var root=spec.getRootList().get(0);
        var items=spec.getSelectClause().getSelections();
        ReadWitness.require(root.getJavaType()==domain && root.getSqmJoins().isEmpty()
            && items.size()==1 && items.get(0).getSelectableNode()==root,"JPQL requires unjoined entity selection");
        ReadWitness.require(spec.getRestriction() instanceof SqmComparisonPredicate comparison
            && !comparison.isNegated() && comparison.getSqmOperator()==ComparisonOperator.EQUAL
            && comparison.getRightHandExpression() instanceof SqmNamedParameter<?> bind
            && parameter.value().equals(bind.getName()),"JPQL requires scalar equality to the declared parameter");
        var comparison=(SqmComparisonPredicate)spec.getRestriction();
        String predicate=scalar(comparison.getLeftHandExpression(),root);
        var sort=spec.getSortSpecifications();
        if (sort.isEmpty()) return new DeclaredRead(predicate,"",false);
        var first=sort.get(0);
        ReadWitness.require(sort.size()==1 && !first.isIgnoreCase()
            && (first.getNullPrecedence()==null || first.getNullPrecedence().name().equals("NONE")),
            "unsupported JPQL sort or null precedence");
        return new DeclaredRead(predicate,scalar(first.getSortExpression(),root),first.getSortDirection()==SortDirection.DESCENDING);
    }
}
