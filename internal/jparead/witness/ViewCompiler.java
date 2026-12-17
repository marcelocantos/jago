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

    public String getName() { return "symbolic"; }
    public Integer getOrder() { return 1; }

    String slot(String kind,String value) {
        slots.add(new ReadWitness.ViewPart(kind,value));
        return prefix+slots.size()+"X";
    }

    public String buildLink(IExpressionContext ctx,String base,Map<String,Object> params) {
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
                boolean ok=switch(k) {
                    case "th:fragment" -> true;
                    case "th:remove" -> v.equals("all");
                    case "th:replace" -> v.matches("~\\{[\\w/-]* *:: *\\w+ *\\((?:'[- ./\\w]+'|#\\{[\\w.]+\\}|~\\{::\\w+\\}|, *)+\\)\\}");
                    case "th:href","th:src" -> v.matches("@\\{/[\\w./-]*\\}|@\\{__\\$\\{\\w+\\}__\\}");
                    case "th:text","th:title","th:insert" -> v.matches("[#$]\\{[\\w.]+\\}");
                    case "th:class" -> v.matches("[\\w-]+|'[\\w -]+'\\+\\$\\{\\w+\\}|\\$\\{\\w+==\\w+ \\? '[\\w -]+' : '[\\w -]+'\\}");
                    default -> false;
                };
                ReadWitness.require(ok,"unsupported template attribute "+k);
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
            ReadWitness.require(!src.contains("[[") && !src.contains("[(") && !src.replaceAll("<!-- [ ()a-zA-Z:-]+ -->","").contains("<!--"),"inline template expression or comment");
            validate(new DOMMarkupParser(ParseConfiguration.htmlConfiguration()).parse(src),Set.of());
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

    String render(String name,Map<String,Object> model) {
        try { return engine.process(name,new Context(Locale.ROOT,model)); }
        catch (RuntimeException ex) {
            for (Throwable t=ex;t!=null;t=t.getCause()) if (t instanceof UnsupportedOperationException u) throw u;
            throw new UnsupportedOperationException("unsupported template "+name+": "+ex.getMessage(),ex);
        }
    }

    SpringTemplateEngine engine;

    public ReadWitness.View compile(ReadExtensions extensions,Class<?> controller,String name,int status) throws Exception {
        this.status=status;
        var ctx=extensions.ctx;
        form=controller==null ? null : EmptyForm.resolve(controller,extensions);
        if (status!=0) errorDefaults(ctx,status);
        return compile(extensions,name,status!=0 ? Map.of("status",status) : form==null ? Map.of() : form.model(ctx),Map.of());
    }

    ReadWitness.View compile(ReadExtensions extensions,String name,Map<String,Object> model,Map<String,String> values) throws Exception {
        var ctx=extensions.ctx;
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
        engine=new SpringTemplateEngine();
        engine.setTemplateResolver(this);
        engine.setLinkBuilder(this);
        engine.setMessageResolver(this);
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
        return new ReadWitness.View(status,parts,bundles);
    }
}
