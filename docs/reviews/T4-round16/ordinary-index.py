from collections import defaultdict
from pathlib import Path
import csv,json,sys,yaml
from archives import JARS
w,s,c,d=map(Path,sys.argv[1:])
cat=yaml.safe_load((w/"packs/catalog.yaml").read_text())
ordinary=cat["ordinary_annotations"]
direct={x for values in cat["annotation_participants"].values() for x in values}
decisions={}
def group(prefix,names,verdict,why,consumer):
    for n in names.split(): decisions[prefix+n]=(verdict,why,consumer)
spring="org/springframework/"
group(spring+"stereotype/","Repository","role","Installs persistence exception-translation advice when enabled.","PersistenceExceptionTranslationPostProcessor")
group(spring+"stereotype/","Controller","handler","Selects an eligible MVC handler class.","RequestMappingHandlerMapping")
group(spring+"web/bind/annotation/","RestController RequestMapping GetMapping PutMapping DeleteMapping PatchMapping PostMapping","handler","Installs handler methods on eligible controller beans. Composed mappings go through RequestMapping.","RequestMappingHandlerMapping")
group(spring+"context/annotation/","Scope","definition","Changes the bean scope and can install a scoped proxy and a target bean definition.","AnnotationScopeMetadataResolver")
group(spring+"web/context/annotation/","SessionScope RequestScope ApplicationScope","definition","Composes Scope with a scoped proxy default. The scope resolver and scoped proxy utilities change the registry.","AnnotationScopeMetadataResolver")
group(spring+"data/repository/","RepositoryDefinition","role","Selects a repository interface even when it does not extend Repository.","RepositoryComponentProvider")
group(spring+"data/repository/","NoRepositoryBean","negative selection","Suppresses the repository definition for this type.","RepositoryComponentProvider")
group(spring+"data/repository/cdi/","Eager","definition","Marks a CDI repository for eager initialization.","CdiRepositoryExtensionSupport")
group(spring+"boot/jackson/","JsonComponent","role","Discovers the bean and registers its serializer/deserializer or those nested on its class.","JsonComponentModule")
group("org/apache/ibatis/annotations/","Mapper","role","The default Boot mapper registrar selects annotated interfaces and installs mapper factories.","AutoConfiguredMapperScannerRegistrar")
group("org/aspectj/lang/annotation/","Before After AfterReturning AfterThrowing Around","callback on aspect","Selects an advice method. The containing aspect is ordinarily covered independently by Aspect.","ReflectiveAspectJAdvisorFactory")
group("org/aspectj/lang/annotation/","DeclareMixin","weaver registration","The archived AspectJ weaver parses the factory method to introduce a mixin. An active weaving configuration is required.","AtAjAttributes.handleDeclareMixinAnnotation")
group("org/aspectj/lang/annotation/","DeclareParents","advisor on aspect","Installs an introduction advisor from an aspect field; this placement does not make a standalone method host.","ReflectiveAspectJAdvisorFactory")
group(spring+"context/annotation/","Primary Fallback Lazy DependsOn Description Role","definition property","Writes candidate priority, lazy state, dependency order, description or infrastructure role on an existing definition.","AnnotationConfigUtils")
group(spring+"stereotype/","Component Service","bean discovery","Registers ordinary component candidates. No independent extension role follows from being a managed bean.","ClassPathScanningCandidateComponentProvider")
group(spring+"data/annotation/","Persistent","provider model","Can seed the Mongo/Couchbase initial managed-entity set.","MongoDataConfiguration")
group("org/hibernate/annotations/","TypeRegistration TypeRegistrations CollectionTypeRegistration CollectionTypeRegistrations CompositeTypeRegistration CompositeTypeRegistrations ConverterRegistration ConverterRegistrations EmbeddableInstantiatorRegistration EmbeddableInstantiatorRegistrations JavaTypeRegistration JavaTypeRegistrations JdbcTypeRegistration JdbcTypeRegistrations TypeDef TypeDefs GenericGenerator GenericGenerators","provider registration","Registers a provider type, converter, instantiator, generator or descriptor named by a mapping. The holder and implementation may differ.","AnnotationBinder")
group("org/hibernate/annotations/","AttributeBinderType TypeBinderType IdGeneratorType ValueGenerationType","provider registration","Meta-annotation names a binder or generator implementation selected by the provider.","Binder")
group("org/apache/ibatis/annotations/","SelectProvider SelectProvider$List InsertProvider InsertProvider$List DeleteProvider DeleteProvider$List UpdateProvider UpdateProvider$List","provider registration","Installs a provider-backed mapped statement; the invoked provider can differ from the declaring mapper.","MapperAnnotationBuilder")
for ns in ["javax","jakarta"]:
    group(ns+"/persistence/","ExcludeDefaultListeners ExcludeSuperclassListeners","provider negative selection","Changes the provider's installed entity callback set. It suppresses listeners rather than adding a method on the holder.","CallbackDefinitionResolver")
    group(ns+"/xml/bind/annotation/","XmlRegistry XmlElementDecl","provider registration","JAXB registry discovery or element-factory declaration, in the XML binding model.","RegistryInfoImpl")
group(spring+"beans/factory/annotation/","Qualifier","selection metadata","Narrows candidate matching. A registrar writing a synthetic qualifier does not prove the annotated class gains a role.","QualifierAnnotationAutowireCandidateResolver")
group(spring+"stereotype/","Indexed","selection metadata","Hints a candidate index; indexed status alone does not register a class.","ClassPathScanningCandidateComponentProvider")
group(spring+"web/bind/annotation/","CrossOrigin RequestBody","handler metadata","Adjusts CORS or consumes conditions on a handler already selected.","RequestMappingHandlerMapping")
group("org/aspectj/lang/annotation/","Pointcut","advisor metadata","Supplies an expression referenced by advice; the annotated method is excluded from advice method selection.","ReflectiveAspectJAdvisorFactory")
group("org/apache/ibatis/annotations/","Lang CacheNamespace","provider registration","Instantiates or selects a language driver or second-level cache for the mapped statements/namespace.","MapperAnnotationBuilder")
for ns in ("com/fasterxml/jackson","tools/jackson"):
    group(ns+"/databind/annotation/","JsonTypeResolver JsonTypeIdResolver JsonValueInstantiator JsonSerialize JsonDeserialize JsonNaming","provider registration","Jackson introspection can install a named resolver, instantiator, codec, converter, builder or naming strategy. This need not be an extension on the annotated holder.","JacksonAnnotationIntrospector")
for ns in ("javax","jakarta"):
    group(ns+"/persistence/","Convert Converts","provider registration","Chooses an attribute converter on another class for mapped data.","Converter")
    group(ns+"/validation/executable/","ValidateOnExecution","provider selection policy","Can govern executable validation in a CDI-integrated provider. No installed CDI consumer was identified in these Spring boots.","")
    group(ns+"/validation/","Constraint","provider registration","Provider reads validatedBy from the constraint declaration to select validators.","ConstraintHelper")
    group(ns+"/xml/bind/annotation/adapters/","XmlJavaTypeAdapter XmlJavaTypeAdapters","provider registration","JAXB binds an adapter on another class, potentially at package scope.","Adapter")
group("org/hibernate/annotations/","Type CompositeType CollectionType JavaType JdbcType GeneratorType UuidGenerator GenericGenerator GenericGenerators EmbeddableInstantiator Persister Tuplizer Tuplizers PropertyRef Mutability SortComparator MapKeyType MapKeyCompositeType TypeDef TypeDefs","provider mapping","Mapping can supply a named implementation or change its use. It does not give the holding model a Spring bean role by itself.","Binder")
fallback=[
("org/aspectj/","AspectJ metadata; native weaving differs from Spring proxy advice."),
("org/apache/ibatis/","Mapped statement, cache, argument, result or provider metadata on a mapper."),
("org/hibernate/annotations/","Hibernate mapping metadata, which can name mapping implementations on other classes."),
("org/hibernate/validator/","A validation constraint or metadata describing one."),
("lombok/","Compiler or source-generation input."),
("org/mapstruct/","Compiler mapper generation, including generated calls to before/after methods."),
("io/swagger/","API documentation metadata."),("org/springdoc/","API documentation metadata."),
("org/springframework/data/","Spring Data mapping, binding or query metadata."),
("org/springframework/web/bind/","Request, response or controller metadata."),
("org/springframework/format/","Formatter selection for a bound value."),
("org/springframework/boot/context/properties/","Property binding metadata."),
("org/springframework/core/annotation/","Annotation aliasing or execution order."),
("com/fasterxml/","Jackson binding metadata, including members and serializers selected for data conversion."),
("tools/jackson/","Jackson binding metadata, including members and serializers selected for data conversion."),
]
def default(a):
    if "/persistence/" in a: return "Persistence mapping, query or injection metadata."
    if "/validation/" in a:return "Bean Validation constraint, placement or validation metadata."
    if "/xml/bind/" in a:return "JAXB data binding metadata."
    return next((why for p,why in fallback if a.startswith(p)),"Nullness, compatibility, code generation or descriptive metadata.")
seen=defaultdict(set);sites=defaultdict(set); uses=defaultdict(set); samples=defaultdict(set); seed=defaultdict(set); installed=defaultdict(set)
declarations=defaultdict(set);contained_by=defaultdict(set)
for n in JARS:
    for line in (s/"all-probes"/n/"meta.tsv").read_text().splitlines():
        a,retention,meta,returns=line.split("\t")
        declarations[a].add((retention,meta,returns))
        for element in returns.split(","):
            if element:contained_by[element].add(a)
    p=s/"audit"/(n+".tsv")
    names={line.split("\t")[1] for line in p.open() if line.startswith("declaration\t")}
    for line in (s/"all-probes"/n/"results.tsv").read_text().splitlines():
        a,place,kind,via=line.split("\t")
        seed[a].add((n,place,kind))
    for line in p.open():
        z=line.rstrip("\n").split("\t")
        if len(z)!=5 or z[1] not in names:continue
        kind,a,jar,owner,member=z
        if kind=="declaration":seen[a].add(n); installed[a].add(jar)
        elif kind=="carrier":
            uses[a].add(n)
            if jar=="application" or jar.startswith({"portal":"mall-","mall":"mall-","shenyu":"shenyu-","lite":"litemall-","eladmin":"eladmin-","rest":"spring-petclinic-"}[n]):
                sites[a].add((n,owner,member))
        elif kind in ("literal","invoke","name"):
            samples[a].add((owner,member.split("(")[0],jar))
def table(file,head,rows):
    with (d/(file+".tsv")).open("w") as f:
        t=csv.writer(f,delimiter="\t",lineterminator="\n");t.writerow(head);t.writerows(rows)
rows=[];focus=[];carriers=[];prefixrows=[]
for a in sorted(seen):
    prefix=next(p for p in ordinary if p==a or p.endswith("/") and a.startswith(p))
    v,why,preferred=decisions.get(a,("ordinary within host-role boundary",default(a),""))
    if a in direct: v,why="participant precedence","Explicit annotation_participants entry."
    elif any(k!="absent" for _,_,k in seed[a]):v,why="composed participant","The archived declaration carries a classified participant annotation."
    refs=sorted(samples[a],key=lambda x:(not bool(preferred and preferred in x[0]),x[1] in ("annotationType","<clinit>"), x[0].startswith(a), x[0],x[1]))
    evidence=" | ".join(o+"."+m+" ["+j+"]" for o,m,j in refs[:3])
    if not evidence and preferred:evidence="Composed or indirect consumer: "+preferred
    indirect=[]
    for retention,meta,returns in sorted(declarations[a]):
        for child in returns.split(","):
            if not child:continue
            if any(x.endswith("/Constraint") for _,markers,_ in declarations.get(child,()) for x in markers.split(",")):
                indirect.append("constraint array "+child+" -> ConstraintHelper.getConstraintsFromMultiValueConstraint")
            elif child in direct:indirect.append("nested "+child+" -> sweep.nestedAnnotations; actual element required")
        if retention!="RUNTIME":indirect.append(retention+" retention")
        for marker in meta.split(","):
            if not marker:continue
            if marker.endswith("/Constraint"):
                indirect.append(marker+" -> ConstraintHelper.isConstraintAnnotation")
            elif samples.get(marker):
                o,m,_=min(samples[marker]);indirect.append(marker+" -> "+o+"."+m)
    for parent in sorted(contained_by[a]):
        if parent==a or not samples[parent]:continue
        o,m,_=min(samples[parent]);indirect.append("element of "+parent+" -> "+o+"."+m)
    flags=",".join(n for n in JARS if n in seen[a])
    use=",".join(n for n in JARS if any(z[0]==n for z in sites[a]))
    row=[a,prefix,flags,",".join(sorted(installed[a])),v,why,"; ".join(n+" "+p+" "+k for n,p,k in sorted(seed[a])),evidence or "No direct literal/accessor/name observed",use or "-",",".join(sorted(uses[a])) or "-","; ".join(sorted({r[0] for r in declarations[a]}))," | ".join(dict.fromkeys(indirect)) or "-"]
    rows.append(row)
    if a in decisions and v not in ("participant precedence","composed participant","handler metadata","advisor metadata","selection metadata"):
        focus.append(row)
        carriers.extend((a,*z) for z in sorted(sites[a]))
for p in ordinary:
    matches=[r for r in rows if r[1]==p]
    counts=defaultdict(int)
    for r in matches:counts[r[4]]+=1
    prefixrows.append((p,len(matches),"; ".join(f"{k} ({v})" for k,v in sorted(counts.items())) or "absent from all six archives"))
head=["annotation","catalogue entry","classpaths","declaring archives","judgement","basis","isolated CLI by service / placement / kind","archived consumer evidence","first-party carriers in","classpaths with any carrier","class-file retention","indirect evidence"]
table("ordinary-annotations",head,rows);table("ordinary-exceptions",head,focus)
table("ordinary-carriers",["annotation","service","first-party carrier","placement"],carriers)
table("ordinary-entries",["catalogue entry","distinct annotation declarations","result"],prefixrows)
