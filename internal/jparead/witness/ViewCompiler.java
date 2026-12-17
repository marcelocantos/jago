// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.util.*;
import java.util.jar.JarFile;
import java.util.regex.Pattern;
import org.attoparser.config.ParseConfiguration;
import org.attoparser.dom.*;
import org.springframework.context.ApplicationContext;
import org.springframework.web.servlet.resource.ResourceUrlProvider;
import org.thymeleaf.context.*;
import org.thymeleaf.spring6.SpringTemplateEngine;
import org.thymeleaf.spring6.templateresolver.SpringResourceTemplateResolver;
import org.thymeleaf.spring6.view.ThymeleafViewResolver;
import org.thymeleaf.templateresolver.*;
import org.thymeleaf.templatemode.TemplateMode;

// Partial evaluation of a model-free view. Thymeleaf expands the static
// fragment graph. Links and messages remain symbolic, even on the initial
// request. There is no servlet request or handler invocation at compile time.
final class ViewCompiler implements ReadWitness.ViewMapper, ITemplateResolver,
        org.thymeleaf.messageresolver.IMessageResolver,org.thymeleaf.linkbuilder.ILinkBuilder {
    final List<ReadWitness.ViewPart> slots=new ArrayList<>();
    final Set<String> messages=new TreeSet<>();
    final String prefix="JAGO"+UUID.randomUUID().toString().replace("-","")+"X";
    SpringResourceTemplateResolver resolver;
    ResourceUrlProvider resources;
    EmptyForm form;
    int status;
    // Set while compiling a view over a loaded graph (SymbolicView).
    SymbolicView view;
    boolean measuring;
    final Map<String,Document> sources=new HashMap<>();
    final List<ReadWitness.ViewPart> blocks=new ArrayList<>();

    public String getName() { return "symbolic"; }
    public Integer getOrder() { return 1; }

    String slot(String kind,String value) {
        slots.add(new ReadWitness.ViewPart(kind,value));
        return prefix+slots.size()+"X";
    }

    // A value Thymeleaf writes, as a slot. While measuring, a text value is
    // written as every character between bracketing markers.
    String valueSlot(SymbolicView.Sym s) {
        SymbolicView.Val v;
        try { v=view.text(s.val); }
        catch (RuntimeException e) { throw e; }
        catch (Exception e) { throw new UnsupportedOperationException("unsupported view value",e); }
        ReadWitness.require(v.kind()==SymbolicView.Kind.STRING || v.kind()==SymbolicView.Kind.INT || v.kind()==SymbolicView.Kind.LONG
            || v.kind()==SymbolicView.Kind.ABSENT,
            "view writes a "+v.kind()+" value");
        slots.add(new ReadWitness.ViewPart("eval",v.kind().name(),"",v.expr(),List.of(),""));
        int n=slots.size();
        if (measuring && v.kind()==SymbolicView.Kind.STRING) return prefix+"B"+n+"X"+ALL+prefix+"F"+n+"X";
        return prefix+n+"X";
    }

    int block(ReadWitness.ViewPart part) {
        blocks.add(part);
        return blocks.size();
    }

    public String buildLink(IExpressionContext ctx,String base,Map<String,Object> params) {
        // A relative link of a graph view, whose address may embed integer
        // values. The resource chain matches no relative path, so the
        // address is written as it is (checked on each sample).
        if (view!=null && !base.startsWith("/")) {
            ReadWitness.require((params==null || params.isEmpty()) && !base.contains("..")
                && base.matches("(?:"+prefix+"\\d+X|[\\w.-])(?:"+prefix+"\\d+X|[\\w./-])*"),"unsupported template link");
            var embedded=Pattern.compile(prefix+"(\\d+)X").matcher(base);
            while (embedded.find()) ReadWitness.require(slots.get(Integer.parseInt(embedded.group(1))-1).value().equals("INT"),
                "a link embeds a non-integer value");
            ReadWitness.require(base.contains(prefix) || resources.getForLookupPath(base)==null,"versioned relative link");
            return slot("link",base);
        }
        // Over a loaded model, a context-relative link may carry a query
        // whose values embed integers. The resource chain looks up the path
        // alone; it must be no versioned resource.
        if (view!=null && (base.contains(prefix) || base.contains("?"))) {
            int q=base.indexOf('?');
            String file=q<0 ? base : base.substring(0,q);
            ReadWitness.require((params==null || params.isEmpty()) && file.matches("/[\\w./-]*") && !file.contains(prefix)
                && !base.startsWith("//") && !base.contains("..") && q>=0
                && base.substring(q+1).matches("(?:"+prefix+"\\d+X|[\\w.=-])*"),"unsupported template link");
            var embedded=Pattern.compile(prefix+"(\\d+)X").matcher(base);
            while (embedded.find()) ReadWitness.require(slots.get(Integer.parseInt(embedded.group(1))-1).value().equals("INT"),
                "a link embeds a non-integer value");
            ReadWitness.require(resources.getForLookupPath(file)==null,"versioned link with a query");
            return slot("link",base);
        }
        ReadWitness.require(base.matches("/[\\w./-]*") && !base.startsWith("//") && !base.contains("..")
            && (params==null || params.isEmpty()),"unsupported template link");
        var versioned=resources.getForLookupPath(base);
        return slot("link",versioned==null ? base : versioned);
    }
    public String resolveMessage(ITemplateContext ctx,Class<?> origin,String key,Object[] args) {
        ReadWitness.require(args==null || args.length==0,"message arguments");
        messages.add(key);
        return slot("message",key);
    }
    public String createAbsentMessageRepresentation(ITemplateContext ctx,Class<?> origin,String key,Object[] args) {
        throw new UnsupportedOperationException("unresolved message "+key);
    }

    // Only fragment arguments can introduce variables. In particular, never
    // treat request, session or arbitrary model expressions as constants.
    void validate(INestableNode node,Set<String> bound) {
        for (var child:node.getChildren()) if (child instanceof Element e) {
            var attrs=e.getAttributeMap();
            var scope=new HashSet<>(bound);
            var fragment=attrs.get("th:fragment");
            if (fragment!=null) {
                ReadWitness.require(fragment.matches("\\w+ *\\(\\w+(, *\\w+)*\\)"),"unknown fragment signature");
                scope.addAll(Arrays.asList(fragment.substring(fragment.indexOf('(')+1,fragment.length()-1).split(", *")));
            }
            ReadWitness.require(!e.getElementName().contains(":") || e.getElementName().equals("th:block"),"unknown template element");
            if (form!=null && attrs.containsKey("th:with")) {
                var assignment=attrs.get("th:with");
                ReadWitness.require(assignment.matches("\\w+=.+"),"unsupported form expression");
                String rhs=assignment.substring(assignment.indexOf('=')+1);
                ReadWitness.require(rhs.matches("\\$\\{"+Pattern.quote(form.name())+"\\['new'\\]\\} \\? #\\{\\w+\\} : #\\{\\w+\\}") ||
                    rhs.matches("\\$\\{!#fields.hasErrors\\(\\w+\\)\\}"),"unsupported form binding");
                scope.add(assignment.substring(0,assignment.indexOf('=')));
            }
            for (var a:attrs.entrySet()) {
                String k=a.getKey(), v=a.getValue();
                ReadWitness.require(!k.toLowerCase(Locale.ROOT).startsWith("data-th-"),"alternate Thymeleaf syntax");
                if (!k.toLowerCase(Locale.ROOT).startsWith("th:")) continue;
                if (status>0 && ((k.equals("th:switch") && v.equals("$"+"{status}")) ||
                    (k.equals("th:case") && v.matches("[0-9]{3}|\\*")) ||
                    (k.equals("th:text") && v.equals("$"+"{message}")))) continue;
                if (form!=null && formAttribute(k,v,scope)) continue;
                // Over a loaded graph, Thymeleaf's own parse of each of these
                // goes through SymbolicView, which accepts only what it models.
                if (view!=null && switch(k) {
                    case "th:each" -> v.matches("\\w+(, *\\w+)? *: *\\$\\{(?:[\\w.]+|#numbers\\.sequence\\([\\w.]+, *[\\w.]+\\))\\}");
                    case "th:if","th:unless" -> v.matches("\\$\\{[\\w.]+(?: *(?:==|!=|>=|<=|>|<) *[\\w.]+)?\\}");
                    case "th:object" -> v.matches("\\$\\{\\w+\\}");
                    case "th:text" -> v.matches("[$*]\\{[^{}]+\\}");
                    case "th:href" -> v.matches("@\\{(?:[\\w./-]|__\\$\\{[\\w.]+\\}__)+\\}")
                        || v.matches("@\\{'(?:[\\w./?=-]|__\\$\\{[\\w.]+(?: [-+] [\\w.]+)?\\}__)+'\\}");
                    default -> false;
                }) continue;
                boolean ok=switch(k) {
                    case "th:fragment" -> true;
                    case "th:remove" -> v.equals("all");
                    case "th:replace" -> v.matches("~\\{[\\w/-]* *:: *\\w+ *\\((?:'[- ./\\w]+'|#\\{[\\w.]+\\}|~\\{::\\w+\\}|, *)+\\)\\}");
                    case "th:href","th:src" -> v.matches("@\\{/[\\w./-]*\\}|@\\{__\\$\\{\\w+\\}__\\}");
                    case "th:text","th:title","th:insert" -> v.matches("[#$]\\{[\\w.]+\\}");
                    case "th:class" -> v.matches("[\\w-]+|'[\\w -]+'\\+\\$\\{\\w+\\}|\\$\\{\\w+==\\w+ \\? '[\\w -]+' : '[\\w -]+'\\}");
                    default -> false;
                };
                ReadWitness.require(ok,"unsupported template attribute "+k+(k.equals("th:utext")?" (unescaped text)":""));
                var refs=Pattern.compile("(?:\\$\\{|==)([\\w.]+)").matcher(v);
                while (refs.find()) ReadWitness.require(scope.contains(refs.group(1)),"unbound template variable "+refs.group(1));
            }
            validate(e,scope);
        }
    }

    boolean formAttribute(String key,String v,Set<String> scope) {
        return switch(key) {
            case "th:object" -> v.equals("$"+"{"+form.name()+"}");
            case "th:action" -> v.matches("@\\{/[\\w/-]+\\}");
            case "th:with" -> true; // validated before variable references
            case "th:for","th:switch","th:if" -> v.equals("$"+"{#fields.hasAnyErrors()}") ||
                (v.matches("\\$\\{!?\\w+\\}") && scope.contains(v.substring(2,v.length()-1).replace("!","")));
            case "th:case" -> v.equals("'text'") || v.equals("'date'");
            case "th:min" -> v.matches("\\$\\{\\w+\\}");
            case "th:class" -> v.matches("\\$\\{'[\\w-]+' \\+ \\(\\w+ \\? '' : ' [\\w-]+'\\)\\}");
            case "th:field","th:errors" -> (v.matches("\\*\\{\\w+\\}") && form.fields().contains(v.substring(2,v.length()-1))) ||
                (v.matches("\\*\\{__\\$\\{\\w+\\}__\\}") && scope.contains(v.substring(6,v.length()-4)));
            case "th:each" -> v.matches("\\w+ : \\$\\{#fields.allErrors\\(\\)\\}") && scope.add(v.split(" ")[0]);
            default -> false;
        };
    }

    public TemplateResolution resolveTemplate(org.thymeleaf.IEngineConfiguration cfg,String owner,String name,Map<String,Object> attrs) {
        ReadWitness.require(name.matches("[\\w/-]+"),"non-literal view");
        var resolved=resolver.resolveTemplate(cfg,owner,name,attrs);
        ReadWitness.require(resolved!=null && resolved.getTemplateMode()==TemplateMode.HTML &&
            !resolved.getUseDecoupledLogic(),"unsupported template resolver");
        try (var in=resolved.getTemplateResource().reader()) {
            var w=new java.io.StringWriter();
            in.transferTo(w);
            String src=w.toString();
            // Over a loaded model, Thymeleaf's text inlining of an escaped
            // [[${...}]] evaluates through SymbolicView like th:text.
            String inline=view!=null ? src.replaceAll("\\[\\[\\$\\{[^{}\\[\\]]+\\}\\]\\]","") : src;
            ReadWitness.require(!inline.contains("[[") && !inline.contains("[(") && !src.replaceAll("<!-- [ ()a-zA-Z:-]+ -->","").contains("<!--"),
                inline.contains("[(") ? "inline unescaped text" : "inline template expression or comment");
            var dom=new DOMMarkupParser(ParseConfiguration.htmlConfiguration()).parse(src);
            sources.put(name,dom);
            validate(dom,Set.of());
        } catch (java.io.IOException | org.attoparser.ParseException ex) {
            throw new UnsupportedOperationException("cannot read template "+name,ex);
        }
        return resolved;
    }

    static void errorDefaults(ApplicationContext ctx,int code) throws Exception {
        String pkg="org.springframework.boot.webmvc.autoconfigure.error.";
        var basic=ctx.getBean("basicErrorController");
        ReadWitness.require(basic.getClass().getName().equals(pkg+"BasicErrorController") &&
            ctx.getBean("errorAttributes").getClass().getName().equals("org.springframework.boot.webmvc.error.DefaultErrorAttributes")
            && ctx.getBeansWithAnnotation(org.springframework.web.bind.annotation.ControllerAdvice.class).isEmpty(),
            "custom error handler");
        var props=ReadExtensions.field(basic,"errorProperties");
        var defaults=props.getClass().getDeclaredConstructor().newInstance();
        for (String key:List.of("getPath","getIncludeStacktrace","getIncludeMessage","getIncludeBindingErrors","getIncludePath","isIncludeException")) {
            var getter=props.getClass().getMethod(key);
            ReadWitness.require(Objects.equals(getter.invoke(props),getter.invoke(defaults)),"custom error property "+key);
        }
        for (var resolver:ctx.getBeansOfType(Class.forName(pkg+"ErrorViewResolver")).values())
            ReadWitness.require(resolver.getClass().getName().equals(pkg+"DefaultErrorViewResolver"),"custom error view resolver");
        for (String prefix:List.of("templates/","static/","public/","resources/","META-INF/resources/")) {
            for (String suffix:List.of(Integer.toString(code),code/100+"xx"))
                ReadWitness.require(!ctx.getResource("classpath:/"+prefix+"error/"+suffix+".html").exists(),"status-specific error page");
        }
    }

    public GraphRead.Graph graph(ReadWitness witness,ReadExtensions extensions,Class<?> controller,String path) throws Exception {
        form=EmptyForm.resolve(controller,extensions);
        var graph=new GraphRead(witness).lookup(controller,form.factory(),form.name(),path);
        for (String field:form.fields())
            ReadWitness.require(graph.root().attrs().stream().anyMatch(a->a.property().equals(field) && a.join()==null
                && a.type().equals(String.class.getName())),"form property "+field+" is not a mapped text column");
        ReadWitness.require(graph.root().className().equals(ReadWitness.owner(form.factory().getReturnType())),"form type differs from the loaded entity");
        return graph;
    }

    // Every BMP character except NUL and surrogates, then one astral one.
    static final String ALL;
    static {
        var b=new StringBuilder();
        for (char c=1;c!=0;c++) if (!Character.isSurrogate(c)) b.append(c);
        ALL=b.append("\ud83d\ude00").toString();
    }
    static final String SAMPLE=" !\"#$%&'()*+,-./09:;<=>?@AZ[\\]^_`az{|}~\t\n\r\u00a0\u00eb\u00df\u20ac\u03b1\u2211\u732b\ud83d\ude00";

    static String escape(String value,Map<String,String> table) {
        var b=new StringBuilder();
        value.codePoints().forEach(cp->{
            String c=new String(Character.toChars(cp));
            b.append(table.getOrDefault(c,c));
        });
        return b.toString();
    }

    // Replace message and link markers by their identity. Thymeleaf may
    // resolve a slot that a branch then discards, so numbering differs.
    String canonical(String layout) {
        return Pattern.compile(prefix+"(\\d+)X").matcher(layout).replaceAll(r->{
            var slot=slots.get(Integer.parseInt(r.group(1))-1);
            return java.util.regex.Matcher.quoteReplacement("\0"+slot.kind()+"\0"+slot.value()+"\0");
        });
    }
    static String canonical(ReadWitness.ViewPart part) { return "\0"+part.kind()+"\0"+part.value()+"\0"; }

    // Form values are symbolic. Each loaded property is a marker in the
    // first render. A second render with every character measures how
    // that output context escapes, through Spring's and Thymeleaf's own
    // code. Nulls and a sample string then verify the result.
    public ReadWitness.View compile(ReadExtensions extensions,Class<?> controller,String name,GraphRead.Graph graph) throws Exception {
        var ctx=extensions.ctx;
        ReadWitness.require(form!=null && graph.model().equals(form.name()),"unresolved loaded form");
        var markers=new TreeMap<String,Object>();
        var values=new TreeMap<String,String>();
        var all=new TreeMap<String,Object>();
        for (String f:form.fields()) {
            String marker=prefix+"V"+values.size()+"X";
            values.put(marker,form.name()+"."+f);
            markers.put(f,marker);
            all.put(f,ALL);
        }
        var symbolic=compile(extensions,name,form.model(ctx,markers,false),values);
        slots.clear();
        String measured=canonical(render(name,form.model(ctx,all,false)));
        var parts=new ArrayList<ReadWitness.ViewPart>();
        var tables=new LinkedHashMap<Map<String,String>,String>();
        int pos=0;
        for (var part:symbolic.parts()) {
            if (!part.kind().equals("value")) {
                String expect=part.kind().equals("text")?part.value():canonical(part);
                ReadWitness.require(measured.startsWith(expect,pos),"unstable template output");
                pos+=expect.length();
                parts.add(part);
                continue;
            }
            var table=new TreeMap<String,String>();
            for (int i=0;i<ALL.length();) {
                int cp=ALL.codePointAt(i);
                String c=new String(Character.toChars(cp));
                i+=c.length();
                if (cp!='&' && measured.startsWith(c,pos)) { pos+=c.length(); continue; }
                int end=measured.indexOf(';',pos);
                ReadWitness.require(measured.startsWith("&",pos) && end>pos && end-pos<12 && cp<0x10000,"unrecognised output escaping");
                table.put(c,measured.substring(pos,end+1));
                pos=end+1;
            }
            tables.putIfAbsent(table,"e"+tables.size());
            parts.add(new ReadWitness.ViewPart("value",part.value(),tables.get(table)));
        }
        ReadWitness.require(pos==measured.length(),"unstable template output");
        var escapes=new TreeMap<String,Map<String,String>>();
        tables.forEach((table,id)->escapes.put(id,table));
        var view=new ReadWitness.View(0,parts,symbolic.messages(),escapes);
        var nulls=new TreeMap<String,Object>();
        var samples=new TreeMap<String,Object>();
        for (String f:form.fields()) { nulls.put(f,null); samples.put(f,SAMPLE); }
        for (var sample:List.of(nulls,samples)) {
            slots.clear();
            String actual=canonical(render(name,form.model(ctx,sample,false)));
            var expected=new StringBuilder();
            for (var part:view.parts()) {
                switch (part.kind()) {
                    case "text" -> expected.append(part.value());
                    case "value" -> {
                        var v=(String)sample.get(part.value().substring(form.name().length()+1));
                        expected.append(v==null?"":escape(v,escapes.get(part.escape())));
                    }
                    default -> expected.append(canonical(part));
                }
            }
            ReadWitness.require(actual.equals(expected.toString()),"unverified form value rendering");
        }
        return view;
    }

    String render(String name,Map<String,Object> model) { return render(name,model,Locale.ROOT); }
    String render(String name,Map<String,Object> model,Locale locale) {
        try { return engine.process(name,new Context(locale,model)); }
        catch (RuntimeException ex) {
            for (Throwable t=ex;t!=null;t=t.getCause()) if (t instanceof UnsupportedOperationException u) throw u;
            throw new UnsupportedOperationException("unsupported template "+name+": "+ex.getMessage(),ex);
        }
    }

    SpringTemplateEngine engine;

    // Compile a view over a loaded entity graph: render it once with the
    // graph symbolic (SymbolicView), once more writing every text value as
    // all characters to measure how its context escapes, then render
    // sample graphs through the app's own Thymeleaf configuration in
    // several locales. The runtime must reproduce each sample to serve.
    public ReadWitness.View symbolic(ReadExtensions extensions,String name,GraphRead.Graph graph) throws Exception {
        var models=new ArrayList<Map<String,Object>>();
        for (int seed=0;seed<SAMPLE_ROOTS.length;seed++) models.add(sample(graph.root(),seed,0));
        return symbolic(extensions,name,v->Map.of(graph.model(),v.root(graph.model(),graph.root())),
            models,model->Map.of(graph.model(),instance(graph.root(),model)));
    }

    interface Instantiate { Map<String,Object> apply(Map<String,Object> model) throws Exception; }

    // roots: the symbolic model, built afresh for each render. models: the
    // samples as the runtime receives them; instantiate turns one into the
    // model of real objects the app's own engine renders.
    ReadWitness.View symbolic(ReadExtensions extensions,String name,java.util.function.Function<SymbolicView,Map<String,Object>> roots,
            List<Map<String,Object>> models,Instantiate instantiate) throws Exception {
        var ctx=extensions.ctx;
        view=new SymbolicView(this);
        engine=engine(ctx);
        var evaluator=view.new Evaluator();
        // The Spring dialect refuses a replacement evaluator through its
        // setter; the standard dialect reads it through this getter.
        engine.setDialect(new org.thymeleaf.spring6.dialect.SpringStandardDialect() {
            @Override public org.thymeleaf.standard.expression.IStandardVariableExpressionEvaluator getVariableExpressionEvaluator() { return evaluator; }
        });
        engine.addDialect(view.new Dialect());
        String layout=render(name,roots.apply(view));
        var found=new ArrayList<>(slots);
        var marked=new ArrayList<>(blocks);
        slots.clear();
        blocks.clear();
        measuring=true;
        String measured=render(name,roots.apply(view));
        measuring=false;
        ReadWitness.require(slots.equals(found) && blocks.equals(marked),"unstable template output");
        var tables=new LinkedHashMap<Map<String,String>,String>();
        var written=Pattern.compile(prefix+"B(\\d+)X(.*?)"+prefix+"F\\1X",Pattern.DOTALL).matcher(measured);
        while (written.find()) {
            int n=Integer.parseInt(written.group(1));
            var table=measure(written.group(2));
            tables.putIfAbsent(table,"e"+tables.size());
            var slot=found.get(n-1);
            ReadWitness.require(slot.kind().equals("eval") && slot.escape().isEmpty(),"unstable template output");
            found.set(n-1,new ReadWitness.ViewPart("eval",slot.value(),tables.get(table),slot.expr(),List.of(),""));
        }
        var parts=parse(layout,found,marked);
        var escapes=new TreeMap<String,Map<String,String>>();
        tables.forEach((table,id)->escapes.put(id,table));

        // The app's own dialect and evaluator over real entities.
        engine=engine(ctx);
        var samples=new ArrayList<ReadWitness.Sample>();
        for (var model:models) {
            String output=null;
            for (var locale:SAMPLE_LOCALES) {
                slots.clear();
                String out=canonical(render(name,instantiate.apply(model),Locale.forLanguageTag(locale)));
                ReadWitness.require(output==null || output.equals(out),"view output depends on the locale beyond its messages ("+locale+")");
                output=out;
            }
            samples.add(new ReadWitness.Sample(model,output));
        }
        view=null;
        return new ReadWitness.View(0,parts,bundles(ctx),escapes,samples);
    }

    // A view over one page of a repository's findAll (PageView): the page
    // number and total pages are ints, the total elements a long, and the
    // content a list of the root entity, whose many-to-many set its getter
    // returns sorted (SymbolicView.relations).
    public ReadWitness.View paged(ReadExtensions extensions,PageView.Plan plan,ReadWitness.Entity root,ReadWitness.Relation rel) throws Exception {
        var ctx=extensions.ctx;
        var resolver=ctx.getBean(ThymeleafViewResolver.class);
        // RedirectView with the context path and sendRedirect's 302.
        ReadWitness.require(resolver.isRedirectContextRelative() && resolver.isRedirectHttp10Compatible(),"unsupported redirect view");
        var node=node(root);
        var element=rel==null ? null : node(rel.child());
        java.util.function.Function<SymbolicView,Map<String,Object>> roots=v->{
            if (rel!=null) {
                v.relations.put(node.className(),rel);
                v.elements.put(node.className(),element);
                v.orderedBy.put(element.className(),rel.sort());
            }
            var m=new LinkedHashMap<String,Object>();
            m.put(plan.current(),v.root(plan.current(),new SymbolicView.Val(ReadWitness.Expr.of("var",plan.current()),SymbolicView.Kind.INT,null,false)));
            m.put(plan.total(),v.root(plan.total(),new SymbolicView.Val(ReadWitness.Expr.of("var",plan.total()),SymbolicView.Kind.INT,null,false)));
            m.put(plan.items(),v.root(plan.items(),new SymbolicView.Val(ReadWitness.Expr.of("var",plan.items()),SymbolicView.Kind.LONG,null,false)));
            m.put(plan.list(),v.root(plan.list(),new SymbolicView.Val(ReadWitness.Expr.of("var",plan.list()),SymbolicView.Kind.LIST,node,false)));
            return m;
        };
        return symbolic(extensions,plan.view(),roots,pageSamples(plan,root,rel),model->pageInstance(plan,root,rel,model));
    }

    static GraphRead.Node node(ReadWitness.Entity e) {
        var attrs=new ArrayList<GraphRead.Attr>();
        for (var c:e.columns().subList(1,e.columns().size())) attrs.add(new GraphRead.Attr(c.property(),c.sql(),c.type(),null));
        return new GraphRead.Node(e.className(),e.table(),e.alias(),e.columns().get(0).sql(),attrs,null);
    }

    // Page samples: the first, a middle and the last of several pages, a
    // single page and an empty one; entities with nulls, the special
    // characters, and sets whose sort keys order differently by UTF-16
    // unit, code point and case, or have one element with a null key.
    static final String[] SAMPLE_KEYS={"surgery","Zebra","apple","\uFFFD","\ud83d\ude00","\u00c4rzte",SAMPLE};

    List<Map<String,Object>> pageSamples(PageView.Plan plan,ReadWitness.Entity root,ReadWitness.Relation rel) {
        int[][] pages={{1,3,11,3},{2,2,7,1},{1,1,0,0},{3,5,23,2},{5,5,25,4}};
        var out=new ArrayList<Map<String,Object>>();
        int seed=0;
        for (var p:pages) {
            var m=new LinkedHashMap<String,Object>();
            m.put(plan.current(),p[0]);
            m.put(plan.total(),p[1]);
            m.put(plan.items(),(long)p[2]);
            var list=new ArrayList<Object>();
            for (int k=0;k<p[3];k++,seed++) {
                var e=sampleEntity(root,seed);
                if (rel!=null) {
                    var children=new ArrayList<Object>();
                    // 0: none; 1: one with a null key; otherwise several, distinct.
                    int n=seed%4==0 ? 0 : seed%4==1 ? 1 : 2+seed%5;
                    for (int c=0;c<n;c++) {
                        var child=sampleEntity(rel.child(),seed*7+c);
                        if (n==1) child.put(rel.sort(),null);
                        else child.put(rel.sort(),SAMPLE_KEYS[(seed+c)%SAMPLE_KEYS.length]+(c>=SAMPLE_KEYS.length?c:""));
                        children.add(child);
                    }
                    e.put(rel.json(),children);
                }
                list.add(e);
            }
            m.put(plan.list(),list);
            out.add(m);
        }
        return out;
    }

    Map<String,Object> sampleEntity(ReadWitness.Entity e,int seed) {
        var m=new LinkedHashMap<String,Object>();
        m.put(e.columns().get(0).property(),seed==3 ? Integer.MAX_VALUE : ++nextId);
        int i=0;
        for (var c:e.columns().subList(1,e.columns().size())) {
            i++;
            boolean none=(seed+i)%3==1;
            m.put(c.property(),none ? null : switch (c.type()) {
                case "java.lang.String" -> SAMPLE+" "+c.property()+seed;
                case "java.lang.Integer" -> seed*1000+i;
                case "java.lang.Long" -> Long.MAX_VALUE-seed;
                case "java.lang.Boolean" -> seed%2==0;
                default -> throw new UnsupportedOperationException("unsupported sample type "+c.type());
            });
        }
        return m;
    }

    @SuppressWarnings("unchecked")
    Map<String,Object> pageInstance(PageView.Plan plan,ReadWitness.Entity root,ReadWitness.Relation rel,Map<String,Object> model) throws Exception {
        var m=new LinkedHashMap<String,Object>();
        m.put(plan.current(),model.get(plan.current()));
        m.put(plan.total(),model.get(plan.total()));
        m.put(plan.items(),model.get(plan.items()));
        var list=new ArrayList<Object>();
        for (var e:(List<Map<String,Object>>)model.get(plan.list())) {
            Object o=entity(root,e);
            if (rel!=null) {
                var set=new HashSet<Object>();
                for (var child:(List<Map<String,Object>>)e.get(rel.json())) set.add(entity(rel.child(),child));
                set(o,rel.role().substring(rel.role().lastIndexOf('.')+1),set);
            }
            list.add(o);
        }
        m.put(plan.list(),list);
        return m;
    }

    static Object entity(ReadWitness.Entity e,Map<String,Object> json) throws Exception {
        var ctor=Class.forName(e.className().replace('/','.'),false,ViewCompiler.class.getClassLoader()).getDeclaredConstructor();
        ctor.setAccessible(true);
        Object o=ctor.newInstance();
        for (var c:e.columns()) set(o,c.property(),json.get(c.property()));
        return o;
    }

    // How a context wrote every character: the characters it changed.
    static Map<String,String> measure(String written) {
        var table=new TreeMap<String,String>();
        int pos=0;
        for (int i=0;i<ALL.length();) {
            int cp=ALL.codePointAt(i);
            String c=new String(Character.toChars(cp));
            i+=c.length();
            if (cp!='&' && written.startsWith(c,pos)) { pos+=c.length(); continue; }
            int end=written.indexOf(';',pos);
            ReadWitness.require(written.startsWith("&",pos) && end>pos && end-pos<12 && cp<0x10000,"unrecognised output escaping");
            table.put(c,written.substring(pos,end+1));
            pos=end+1;
        }
        ReadWitness.require(pos==written.length(),"unrecognised output escaping");
        return table;
    }

    // Turn the marked layout into parts: slots, and each block's body
    // between its markers. A link that embeds values gets them as body.
    List<ReadWitness.ViewPart> parse(String layout,List<ReadWitness.ViewPart> found,List<ReadWitness.ViewPart> marked) {
        var stack=new ArrayDeque<List<ReadWitness.ViewPart>>();
        var open=new ArrayDeque<Integer>();
        List<ReadWitness.ViewPart> current=new ArrayList<>();
        var m=Pattern.compile(prefix+"([LE]?)(\\d+)X").matcher(layout);
        int offset=0;
        while (m.find()) {
            if (offset<m.start()) current.add(new ReadWitness.ViewPart("text",layout.substring(offset,m.start())));
            int n=Integer.parseInt(m.group(2));
            switch (m.group(1)) {
                case "L" -> { stack.push(current); open.push(n); current=new ArrayList<>(); }
                case "E" -> {
                    ReadWitness.require(!open.isEmpty() && open.pop()==n,"unbalanced template block");
                    var b=marked.get(n-1);
                    var body=current;
                    current=stack.pop();
                    current.add(new ReadWitness.ViewPart(b.kind(),b.value(),"",b.expr(),body,b.sep()));
                }
                default -> {
                    var slot=found.get(n-1);
                    if (slot.kind().equals("link") && slot.value().contains(prefix)) {
                        var body=new ArrayList<ReadWitness.ViewPart>();
                        var e=Pattern.compile(prefix+"(\\d+)X").matcher(slot.value());
                        int at=0;
                        while (e.find()) {
                            if (at<e.start()) body.add(new ReadWitness.ViewPart("text",slot.value().substring(at,e.start())));
                            body.add(value(found.get(Integer.parseInt(e.group(1))-1)));
                            at=e.end();
                        }
                        if (at<slot.value().length()) body.add(new ReadWitness.ViewPart("text",slot.value().substring(at)));
                        current.add(new ReadWitness.ViewPart("link","","",null,body,""));
                    } else current.add(slot.kind().equals("eval") ? value(slot) : slot);
                }
            }
            offset=m.end();
        }
        if (offset<layout.length()) current.add(new ReadWitness.ViewPart("text",layout.substring(offset)));
        ReadWitness.require(open.isEmpty(),"unbalanced template block");
        return current;
    }

    // A written value: text values carry their measured escape table.
    static ReadWitness.ViewPart value(ReadWitness.ViewPart slot) {
        ReadWitness.require(slot.kind().equals("eval") && (slot.value().equals("STRING")!=slot.escape().isEmpty()),"unmeasured view value");
        return new ReadWitness.ViewPart("eval","",slot.escape(),slot.expr(),List.of(),"");
    }

    // Sample graphs: varied nulls, the special-character sample in every
    // text column, collections of several, none and one element, and
    // dates at both ends of the four-digit years.
    static final int[] SAMPLE_ROOTS={3,0,1};
    static final String[] SAMPLE_LOCALES={"und","th-TH-u-ca-buddhist-nu-thai","ar-EG","ja-JP-u-ca-japanese","fa-IR","hi-IN-u-nu-deva"};
    int nextId;

    Map<String,Object> sample(GraphRead.Node node,int seed,int depth) {
        var m=new LinkedHashMap<String,Object>();
        m.put("id",depth==0 && seed==2 ? Integer.MAX_VALUE : ++nextId);
        int i=0;
        for (var a:node.attrs()) {
            i++;
            Object v;
            if (a.join()!=null) v=(seed+i)%3==1 ? null : sample(a.join(),seed+i,depth+1);
            else v=switch (a.type()) {
                case "java.lang.String" -> (seed+i)%3==1 ? null : SAMPLE+" "+a.property()+seed;
                case "java.lang.Integer" -> (seed+i)%3==1 ? null : seed*1000+i;
                case "java.time.LocalDate" -> (seed+i)%3==1 ? null :
                    java.time.LocalDate.of(seed%2==0 ? 1+seed : 9999-seed,1+(seed*5+i)%12,1+(seed*7+i)%28).toString();
                default -> throw new UnsupportedOperationException("unsupported sample type "+a.type());
            };
            m.put(a.property(),v);
        }
        if (node.plural()!=null) {
            int count=depth==0 ? SAMPLE_ROOTS[seed] : seed%3;
            var list=new ArrayList<Object>();
            for (int k=0;k<count;k++) list.add(sample(node.plural().element(),seed+k+1,depth+1));
            m.put(node.plural().property(),list);
        }
        return m;
    }

    @SuppressWarnings("unchecked")
    static Object instance(GraphRead.Node node,Map<String,Object> json) throws Exception {
        var type=SymbolicView.type(node);
        var ctor=type.getDeclaredConstructor();
        ctor.setAccessible(true);
        Object o=ctor.newInstance();
        set(o,"id",json.get("id"));
        for (var a:node.attrs()) {
            Object v=json.get(a.property());
            if (v!=null && a.join()!=null) v=instance(a.join(),(Map<String,Object>)v);
            else if (v!=null && a.type().equals("java.time.LocalDate")) v=java.time.LocalDate.parse((String)v);
            set(o,a.property(),v);
        }
        if (node.plural()!=null) {
            var f=GraphRead.field(type,node.plural().property());
            f.setAccessible(true);
            var c=(Collection<Object>)f.get(o);
            ReadWitness.require(c!=null && c.isEmpty(),"collection "+node.plural().property()+" not initialized empty");
            for (var e:(List<Map<String,Object>>)json.get(node.plural().property())) c.add(instance(node.plural().element(),e));
        }
        return o;
    }

    static void set(Object o,String property,Object value) throws Exception {
        var f=GraphRead.field(o.getClass(),property);
        f.setAccessible(true);
        f.set(o,value);
    }

    public ReadWitness.View compile(ReadExtensions extensions,Class<?> controller,String name,int status) throws Exception {
        this.status=status;
        var ctx=extensions.ctx;
        form=controller==null ? null : EmptyForm.resolve(controller,extensions);
        if (status!=0) errorDefaults(ctx,status);
        return compile(extensions,name,status!=0 ? Map.of("status",status) : form==null ? Map.of() : form.model(ctx),Map.of());
    }

    ReadWitness.View compile(ReadExtensions extensions,String name,Map<String,Object> model,Map<String,String> values) throws Exception {
        var ctx=extensions.ctx;
        engine=engine(ctx);
        String layout=render(name,model);
        var parts=new ArrayList<ReadWitness.ViewPart>();
        var match=Pattern.compile(prefix+"V?(\\d+)X").matcher(layout);
        int offset=0;
        while (match.find()) {
            if (offset<match.start()) parts.add(new ReadWitness.ViewPart("text",layout.substring(offset,match.start())));
            var value=values.get(match.group());
            ReadWitness.require(match.group().contains("V")==(value!=null),"unknown template marker");
            parts.add(value!=null ? new ReadWitness.ViewPart("value",value) : slots.get(Integer.parseInt(match.group(1))-1));
            offset=match.end();
        }
        if (offset<layout.length()) parts.add(new ReadWitness.ViewPart("text",layout.substring(offset)));
        return new ReadWitness.View(status,parts,bundles(ctx));
    }

    // A fresh engine with the app's template resolver behind this one, for
    // an engine and view resolver configured as Boot's defaults.
    SpringTemplateEngine engine(ApplicationContext ctx) {
        var actual=ctx.getBean(SpringTemplateEngine.class);
        var view=ctx.getBean(ThymeleafViewResolver.class);
        ReadWitness.require(actual.getClass()==SpringTemplateEngine.class && view.getClass()==ThymeleafViewResolver.class
            && view.getTemplateEngine()==actual && view.getStaticVariables().isEmpty()
            && view.getViewNames()==null && view.getExcludedViewNames()==null
            && actual.getDialects().size()==1 && actual.getDialects().iterator().next().getClass()==org.thymeleaf.spring6.dialect.SpringStandardDialect.class
            && actual.getTemplateResolvers().size()==1 && actual.getTemplateResolvers().iterator().next().getClass()==SpringResourceTemplateResolver.class
            && actual.getLinkBuilders().size()==1 && actual.getLinkBuilders().iterator().next().getClass()==org.thymeleaf.linkbuilder.StandardLinkBuilder.class,
            "unsupported Thymeleaf configuration");
        resolver=(SpringResourceTemplateResolver)actual.getTemplateResolvers().iterator().next();
        resources=ctx.getBean("mvcResourceUrlProvider",ResourceUrlProvider.class);
        var fresh=new SpringTemplateEngine();
        fresh.setTemplateResolver(this);
        fresh.setLinkBuilder(this);
        fresh.setMessageResolver(this);
        return fresh;
    }

    // Every message the renders resolved, for each bundle the jar holds.
    Map<String,Map<String,String>> bundles(ApplicationContext ctx) throws Exception {
        String base=ctx.getEnvironment().getProperty("spring.messages.basename","messages");
        ReadWitness.require(base.matches("[\\w/-]+") && ctx.getBean("messageSource").getClass()==
            org.springframework.context.support.ResourceBundleMessageSource.class,"custom message source");
        var locales=new TreeSet<>(List.of("","en"));
        try (var jar=new JarFile(System.getProperty("app.jar"))) {
            String stem="BOOT-INF/classes/"+base+"_";
            for (var file:jar.stream().map(java.util.jar.JarEntry::getName).filter(n->n.startsWith(stem)).toList()) {
                var s=file.substring(stem.length());
                // ResourceBundle maps nb and nn to no among its candidates; the
                // runtime selects a bundle by language alone, so refuse them.
                ReadWitness.require(s.matches("[a-z]{2,3}\\.properties") && !s.matches("(iw|ji|in|qaa|no|nb|nn)\\..*"),"regional, withdrawn-code, Norwegian or custom message bundle");
                locales.add(s.substring(0,s.indexOf('.')));
            }
        }
        var bundles=new TreeMap<String,Map<String,String>>();
        for (String language:locales) {
            var bundle=new TreeMap<String,String>();
            for (String key:messages) bundle.put(key,org.unbescape.html.HtmlEscape.escapeHtml4Xml(
                ctx.getMessage(key,null,Locale.forLanguageTag(language))));
            bundles.put(language,bundle);
        }
        // "*" is what a locale with no bundle of its own gets: ResourceBundle
        // falls back to the JVM's default locale before the base bundle.
        // qaa is reserved for local use, so no bundle file can name it.
        var fallback=new TreeMap<String,String>();
        for (String key:messages) fallback.put(key,org.unbescape.html.HtmlEscape.escapeHtml4Xml(
            ctx.getMessage(key,null,Locale.forLanguageTag("qaa"))));
        bundles.put("*",fallback);
        return bundles;
    }
}
