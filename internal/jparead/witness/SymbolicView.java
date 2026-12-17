// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.Method;
import java.util.*;
import org.springframework.expression.spel.SpelNode;
import org.springframework.expression.spel.ast.*;
import org.springframework.expression.spel.standard.SpelExpressionParser;
import org.thymeleaf.context.IExpressionContext;
import org.thymeleaf.context.ITemplateContext;
import org.thymeleaf.engine.AttributeName;
import org.thymeleaf.model.*;
import org.thymeleaf.processor.IProcessor;
import org.thymeleaf.processor.element.AbstractAttributeModelProcessor;
import org.thymeleaf.processor.element.IElementModelStructureHandler;
import org.thymeleaf.spring6.expression.SPELVariableExpressionEvaluator;
import org.thymeleaf.standard.expression.*;
import org.thymeleaf.standard.processor.StandardEachTagProcessor;
import org.thymeleaf.standard.processor.StandardIfTagProcessor;
import org.thymeleaf.standard.processor.StandardUnlessTagProcessor;
import org.thymeleaf.templatemode.TemplateMode;
import static org.springframework.asm.Opcodes.*;

// A view whose model is a loaded entity graph is compiled by rendering it
// through Thymeleaf with symbolic values. Every expression Thymeleaf
// evaluates passes through Evaluator, which parses it with Spring's SpEL
// parser and accepts only the node types below; any other node is refused
// by name. th:each, th:if and th:unless are taken over by processors that
// run just before Thymeleaf's own and mark where the repeated element
// begins and ends. The runtime evaluates the recorded expressions; sample
// renders through the app's own engine (ViewCompiler.symbolic) are the
// evidence that it does so as Thymeleaf would.
final class SymbolicView {
    // INTS is a list of Integer (#numbers.sequence); BOOL a comparison.
    enum Kind { STRING, INT, LONG, BOOL, DATE, ENTITY, LIST, INTS, ABSENT }

    // A typed expression. node describes an ENTITY, or a LIST's element.
    // nullable: the value can be null at run time.
    record Val(ReadWitness.Expr expr,Kind kind,GraphRead.Node node,boolean nullable) {}

    // A symbolic model value as Thymeleaf sees it. Each toString is a new
    // value slot, written where Thymeleaf writes the value.
    static final class Sym {
        final Val val;
        final ViewCompiler compiler;
        Sym(ViewCompiler compiler,Val val) { this.compiler=compiler; this.val=val; }
        @Override public String toString() { return compiler.valueSlot(this); }
    }

    final ViewCompiler compiler;
    SymbolicView(ViewCompiler compiler) { this.compiler=compiler; }

    // Names the template read that are not in the model: on this route the
    // model holds only the loaded entity, so they are null, as they are in
    // the app unless a flash attribute or request attribute supplies them.
    final Set<String> absent=new TreeSet<>();
    final Set<String> roots=new TreeSet<>();
    // A page view's root entity reaches its many-to-many set through a
    // getter that sorts the elements by one text property (ReadWitness
    // Model.relation): relations and elements are keyed by the owning
    // class. With equal keys the set's order shows through, so only the
    // sort property of such an element may be read (orderedBy).
    final Map<String,ReadWitness.Relation> relations=new HashMap<>();
    final Map<String,GraphRead.Node> elements=new HashMap<>();
    final Map<String,String> orderedBy=new HashMap<>();

    Sym root(String name,Val val) {
        roots.add(name);
        return new Sym(compiler,val);
    }

    Sym root(String name,GraphRead.Node node) {
        roots.add(name);
        return new Sym(compiler,new Val(ReadWitness.Expr.of("var",name),Kind.ENTITY,node,false));
    }

    static Kind scalar(String type) {
        return switch(type) {
            case "java.lang.String" -> Kind.STRING;
            case "java.lang.Integer" -> Kind.INT;
            case "java.lang.Long" -> Kind.LONG;
            case "java.time.LocalDate" -> Kind.DATE;
            default -> throw new UnsupportedOperationException("unsupported view value type "+type);
        };
    }

    static Class<?> type(GraphRead.Node node) throws Exception {
        return Class.forName(node.className().replace('/','.'),false,SymbolicView.class.getClassLoader());
    }

    // A getter SpEL calls must read its own field and nothing else.
    static void plainGetter(GraphRead.Node node,String property) throws Exception {
        String suffix=Character.toUpperCase(property.charAt(0))+property.substring(1);
        Method getter=null;
        for (var c=type(node);c!=Object.class && getter==null;c=c.getSuperclass())
            for (var m:c.getDeclaredMethods())
                if (m.getName().equals("get"+suffix) && m.getParameterCount()==0 && !m.isBridge()) getter=m;
        ReadWitness.require(getter!=null && java.lang.reflect.Modifier.isPublic(getter.getModifiers()),"no getter for view property "+property);
        var b=new ReadWitness.Body(getter);
        ReadWitness.require(b.is(ALOAD,GETFIELD,ARETURN) && b.vars.equals(List.of(0)) && b.fields.get(0).name().equals(property),
            "view property "+property+" has a computed getter");
    }

    // A property of a value that can be null is read only through ?.,
    // which SpEL answers with null; without it SpEL fails the render.
    Val property(Val base,String name,boolean nullSafe) throws Exception {
        ReadWitness.require(base.kind()==Kind.ENTITY,"property "+name+" of a "+base.kind()+" value");
        ReadWitness.require(nullSafe || !base.nullable(),"property "+name+" of a value that can be null");
        var node=base.node();
        String only=orderedBy.get(node.className());
        ReadWitness.require(only==null || only.equals(name),"property "+name+" of an element ordered only by "+only);
        var e=ReadWitness.Expr.of("prop",name,base.expr());
        var rel=relations.get(node.className());
        if (rel!=null && name.equals(rel.json())) {
            ReadWitness.require(!base.nullable(),"collection of a value that can be null");
            return new Val(ReadWitness.Expr.of("sorted",rel.sort(),e),Kind.LIST,elements.get(node.className()),false);
        }
        if (rel!=null && name.equals(rel.count())) return new Val(e,Kind.INT,null,base.nullable());
        if (name.equals("id")) { plainGetter(node,name); return new Val(e,Kind.INT,null,base.nullable()); }
        for (var a:node.attrs()) if (a.property().equals(name)) {
            plainGetter(node,name);
            return a.join()!=null ? new Val(e,Kind.ENTITY,a.join(),true) : new Val(e,scalar(a.type()),null,true);
        }
        if (node.plural()!=null && node.plural().property().equals(name)) {
            ReadWitness.require(!base.nullable(),"collection of a value that can be null");
            var type=type(node);
            var getter=type.getMethod("get"+Character.toUpperCase(name.charAt(0))+name.substring(1));
            ReadWitness.require(new ReadWitness.Body(getter).collection(GraphRead.field(type,name).getType()==List.class
                ?"java/util/ArrayList":"java/util/LinkedHashSet").equals(name),"computed collection getter "+name);
            return new Val(e,Kind.LIST,node.plural().element(),false);
        }
        throw new UnsupportedOperationException("unmapped view property "+name+" of "+node.className());
    }

    // Thymeleaf writes an entity with its toString. Only a toString that
    // returns getName(), or a constant when that is null, is understood:
    // text yields null for a null entity, the constant for a null name.
    Val text(Val v) throws Exception {
        if (v.kind()!=Kind.ENTITY) return v;
        Method m=type(v.node()).getMethod("toString");
        var b=new ReadWitness.Body(m);
        ReadWitness.require(b.is(ALOAD,INVOKEVIRTUAL,ASTORE,ALOAD,IFNULL,ALOAD,GOTO,LDC,ARETURN) && b.vars.equals(List.of(0,1,1,1))
            && b.calls.size()==1 && b.calls.get(0).name().equals("getName") && b.calls.get(0).descriptor().equals("()Ljava/lang/String;")
            && b.labels.get(b.jumps.get(0))==7 && b.labels.get(b.jumps.get(1))==8 && b.constants.get(0) instanceof String,
            "entity "+m.getDeclaringClass().getName()+" has an unsupported toString");
        var name=property(new Val(v.expr(),v.kind(),v.node(),false),"name",false);
        ReadWitness.require(name.kind()==Kind.STRING,"non-text entity name");
        return new Val(ReadWitness.Expr.of("text",(String)b.constants.get(0),v.expr(),name.expr()),Kind.STRING,null,v.nullable());
    }

    // #temporals.format with a pattern of these fields and separators only.
    // A LocalDate has no zone, and DateTimeFormatter.ofPattern keeps the
    // ISO chronology and ASCII digits in every locale; the samples are
    // rendered in several locales to show it.
    static final Set<String> PATTERN_TOKENS=Set.of("yyyy","MM","dd");

    // Evaluate a SpEL tree over symbolic and constant variables.
    Val eval(SpelNode n,IExpressionContext ctx,Object selection) throws Exception {
        if (n instanceof CompoundExpression) {
            Val base=null;
            String helper=null;
            for (int i=0;i<n.getChildCount();i++) {
                var c=n.getChild(i);
                if (i==0 && c instanceof VariableReference vr) { helper=vr.toStringAST(); continue; }
                if (i==0) { base=eval(c,ctx,selection); continue; }
                if (helper!=null) { base=helperCall(helper,c,ctx,selection); helper=null; continue; }
                ReadWitness.require(c instanceof PropertyOrFieldReference,"unsupported view expression "+c.getClass().getSimpleName());
                var p=(PropertyOrFieldReference)c;
                base=property(base,p.getName(),p.isNullSafe());
            }
            ReadWitness.require(helper==null,"bare expression utility object");
            return base;
        }
        if (n instanceof PropertyOrFieldReference p) {
            if (selection instanceof Sym s) return property(s.val,p.getName(),p.isNullSafe());
            ReadWitness.require(selection==null,"constant selection target");
            return variable(p.getName(),ctx);
        }
        if (n instanceof StringLiteral s) return new Val(ReadWitness.Expr.of("str",(String)s.getLiteralValue().getValue()),Kind.STRING,null,false);
        if (n instanceof IntLiteral i) return new Val(ReadWitness.Expr.of("int",i.getLiteralValue().getValue().toString()),Kind.INT,null,false);
        if (n instanceof OpEQ || n instanceof OpNE || n instanceof OpGT || n instanceof OpLT || n instanceof OpGE || n instanceof OpLE) {
            // SpEL compares two Integers by int value. Any other operand
            // types, or one that can be null, are not modelled.
            var a=eval(n.getChild(0),ctx,selection);
            var b=eval(n.getChild(1),ctx,selection);
            ReadWitness.require(a.kind()==Kind.INT && b.kind()==Kind.INT && !a.nullable() && !b.nullable(),
                "comparison of "+(a.nullable()?"nullable ":"")+a.kind()+" and "+(b.nullable()?"nullable ":"")+b.kind());
            String op=n instanceof OpEQ?"eq":n instanceof OpNE?"ne":n instanceof OpGT?"gt":n instanceof OpLT?"lt":n instanceof OpGE?"ge":"le";
            return new Val(ReadWitness.Expr.of(op,"",a.expr(),b.expr()),Kind.BOOL,null,false);
        }
        if (n instanceof OpMinus || (n instanceof OpPlus && n.getChildCount()==2 && ints(n,ctx,selection))) {
            // SpEL adds and subtracts two Integers in int arithmetic, which
            // wraps on overflow.
            ReadWitness.require(n.getChildCount()==2,"unary arithmetic in a view");
            var a=eval(n.getChild(0),ctx,selection);
            var b=eval(n.getChild(1),ctx,selection);
            ReadWitness.require(a.kind()==Kind.INT && b.kind()==Kind.INT && !a.nullable() && !b.nullable(),
                "arithmetic on "+(a.nullable()?"nullable ":"")+a.kind()+" and "+(b.nullable()?"nullable ":"")+b.kind());
            return new Val(ReadWitness.Expr.of(n instanceof OpPlus?"add":"sub","",a.expr(),b.expr()),Kind.INT,null,false);
        }
        if (n instanceof OpPlus) {
            // SpEL's string concatenation: a null operand reads "null", an
            // Integer its decimal form. Two operands that can both be null
            // fail in SpEL when both are, so they are refused.
            ReadWitness.require(n.getChildCount()==2,"unary arithmetic in a view");
            var a=text(eval(n.getChild(0),ctx,selection));
            var b=text(eval(n.getChild(1),ctx,selection));
            ReadWitness.require((a.kind()==Kind.STRING || b.kind()==Kind.STRING) && textual(a) && textual(b)
                && !(a.nullable() && b.nullable()),"unsupported view arithmetic or concatenation");
            return new Val(ReadWitness.Expr.of("concat","",a.expr(),b.expr()),Kind.STRING,null,false);
        }
        throw new UnsupportedOperationException("unsupported view expression "+n.getClass().getSimpleName()+" "+n.toStringAST());
    }

    static boolean textual(Val v) { return v.kind()==Kind.STRING || v.kind()==Kind.INT || v.kind()==Kind.LONG; }

    // Both operands of a + are integers: SpEL adds instead of concatenating.
    boolean ints(SpelNode n,IExpressionContext ctx,Object selection) throws Exception {
        return eval(n.getChild(0),ctx,selection).kind()==Kind.INT && eval(n.getChild(1),ctx,selection).kind()==Kind.INT;
    }

    Val helperCall(String helper,SpelNode call,IExpressionContext ctx,Object selection) throws Exception {
        ReadWitness.require(call instanceof MethodReference,"unsupported use of "+helper);
        var m=(MethodReference)call;
        String key=helper+"."+m.getName()+"/"+m.getChildCount();
        if (key.equals("#numbers.sequence/2")) {
            // Thymeleaf's NumberUtils.sequence(from, to): from to to
            // inclusive, counting down when from is greater.
            var from=eval(m.getChild(0),ctx,selection);
            var to=eval(m.getChild(1),ctx,selection);
            ReadWitness.require(from.kind()==Kind.INT && to.kind()==Kind.INT && !from.nullable() && !to.nullable(),
                "#numbers.sequence over a "+from.kind()+" and a "+to.kind());
            return new Val(ReadWitness.Expr.of("seq","",from.expr(),to.expr()),Kind.INTS,null,false);
        }
        ReadWitness.require(key.equals("#temporals.format/2"),"unsupported view utility "+key);
        var target=eval(m.getChild(0),ctx,selection);
        ReadWitness.require(target.kind()==Kind.DATE && m.getChild(1) instanceof StringLiteral,"unsupported #temporals.format");
        String pattern=(String)((StringLiteral)m.getChild(1)).getLiteralValue().getValue();
        ReadWitness.require(pattern.matches("[a-zA-Z]+([-/. ][a-zA-Z]+)*"),"unsupported date pattern "+pattern);
        for (String token:pattern.split("[-/. ]")) ReadWitness.require(PATTERN_TOKENS.contains(token),"unsupported date pattern "+pattern);
        return new Val(ReadWitness.Expr.of("date",pattern,target.expr()),Kind.STRING,null,true);
    }

    // A variable is symbolic, a constant fragment argument, or absent from
    // the model.
    Val variable(String name,IExpressionContext ctx) {
        Object v=ctx.getVariable(name);
        if (v instanceof Sym s) return s.val;
        if (v==null && !ctx.containsVariable(name)) {
            ReadWitness.require(name.matches("\\w+") && !roots.contains(name),"unsupported view variable "+name);
            absent.add(name);
            return new Val(ReadWitness.Expr.of("var",name),Kind.ABSENT,null,true);
        }
        if (v instanceof String s) return new Val(ReadWitness.Expr.of("str",s),Kind.STRING,null,false);
        if (v instanceof Integer i) return new Val(ReadWitness.Expr.of("int",i.toString()),Kind.INT,null,false);
        throw new UnsupportedOperationException("unsupported view variable "+name);
    }

    static boolean refersToSym(SpelNode n,IExpressionContext ctx,Object selection) {
        if (selection instanceof Sym) return true;
        if (n instanceof PropertyOrFieldReference p && (ctx.getVariable(p.getName()) instanceof Sym || !ctx.containsVariable(p.getName())))
            return true;
        for (int i=0;i<n.getChildCount();i++) if (refersToSym(n.getChild(i),ctx,selection)) return true;
        return false;
    }

    // Thymeleaf's evaluator for ${...} and *{...}. Expressions over
    // constants only (fragment arguments) are evaluated by Thymeleaf's own
    // SpEL evaluator.
    final class Evaluator implements IStandardVariableExpressionEvaluator {
        public Object evaluate(IExpressionContext ctx,IStandardVariableExpression e,StandardExpressionExecutionContext ec) {
            Object selection=e.getUseSelectionAsRoot() && ctx instanceof ITemplateContext t && t.hasSelectionTarget()
                ? t.getSelectionTarget() : null;
            var ast=new SpelExpressionParser().parseRaw(e.getExpression()).getAST();
            if (!refersToSym(ast,ctx,selection)) return SPELVariableExpressionEvaluator.INSTANCE.evaluate(ctx,e,ec);
            ReadWitness.require(!ec.getPerformTypeConversion(),"converted view expression "+e.getExpression());
            try {
                return new Sym(compiler,eval(ast,ctx,selection));
            } catch (UnsupportedOperationException ex) { throw ex; }
            catch (Exception ex) { throw new UnsupportedOperationException("unsupported view expression "+e.getExpression(),ex); }
        }
    }

    // The text Thymeleaf's iteration writes before every element after the
    // first: the whitespace text just before the element, for the HTML
    // element names in TemplateModelController's own list.
    String precedingWhitespace(IProcessableElementTag tag) throws Exception {
        var f=Class.forName("org.thymeleaf.engine.TemplateModelController").getDeclaredField("ITERATION_WHITESPACE_APPLICABLE_ELEMENT_NAMES");
        f.setAccessible(true);
        var names=(Set<?>)f.get(null);
        if (!names.contains(org.thymeleaf.engine.ElementNames.forHTMLName(tag.getElementCompleteName()))) return "";
        var dom=compiler.sources.get(tag.getTemplateName());
        ReadWitness.require(dom!=null,"unparsed template "+tag.getTemplateName());
        var found=find(dom,tag.getLine(),tag.getCol());
        ReadWitness.require(found!=null,"iterated element not found in its template");
        var siblings=found.getParent().getChildren();
        int i=siblings.indexOf(found);
        if (i>0 && siblings.get(i-1) instanceof org.attoparser.dom.Text t && t.getContent().chars().allMatch(Character::isWhitespace))
            return t.getContent();
        ReadWitness.require(i>0,"iteration as the first child of its parent");
        return "";
    }

    static org.attoparser.dom.Element find(org.attoparser.dom.INestableNode n,int line,int col) {
        for (var c:n.getChildren()) if (c instanceof org.attoparser.dom.Element e) {
            if (e.hasLine() && e.getLine()==line && e.getCol()==col) return e;
            var r=find(e,line,col);
            if (r!=null) return r;
        }
        return null;
    }

    // Model processors that take over iteration and conditions. They keep
    // the element and its other attributes, so Thymeleaf renders the body
    // once, between markers the compiler turns into a part.
    abstract class Marking extends AbstractAttributeModelProcessor {
        Marking(String attr,int precedence) { super(TemplateMode.HTML,"th",null,false,attr,true,precedence-1,false); }
        void wrap(ITemplateContext ctx,IModel model,AttributeName name,String open,String close) {
            var factory=ctx.getModelFactory();
            model.replace(0,factory.removeAttribute((IProcessableElementTag)model.get(0),name));
            model.insert(0,factory.createText(open));
            model.add(factory.createText(close));
        }
    }

    final class Each extends Marking {
        Each() { super("each",StandardEachTagProcessor.PRECEDENCE); }
        protected void doProcess(ITemplateContext ctx,IModel model,AttributeName name,String value,IElementModelStructureHandler sh) {
            try {
                var each=EachUtils.parseEach(ctx,value);
                ReadWitness.require(!each.hasStatusVar(),"iteration status variable");
                String var=each.getIterVar().getStringRepresentation();
                ReadWitness.require(var.matches("\\w+") && !roots.contains(var) && ctx.getVariable(var)==null,"unsupported iteration variable "+var);
                var it=each.getIterable().execute(ctx);
                ReadWitness.require(it instanceof Sym s && (s.val.kind()==Kind.LIST || s.val.kind()==Kind.INTS),"iteration over a constant or a non-list");
                var v=((Sym)it).val;
                var item=v.kind()==Kind.INTS ? new Val(ReadWitness.Expr.of("var",var),Kind.INT,null,false)
                    : new Val(ReadWitness.Expr.of("var",var),Kind.ENTITY,v.node(),false);
                String ws=precedingWhitespace((IProcessableElementTag)model.get(0));
                int id=compiler.block(new ReadWitness.ViewPart("each",var,"",v.expr(),List.of(),ws));
                sh.setLocalVariable(var,new Sym(compiler,item));
                wrap(ctx,model,name,compiler.prefix+"L"+id+"X",compiler.prefix+"E"+id+"X");
            } catch (RuntimeException ex) { throw ex; }
            catch (Exception ex) { throw new UnsupportedOperationException("unsupported th:each "+value,ex); }
        }
    }

    // A condition is decided now when it reads constants or absent names
    // only, as Thymeleaf would decide it. A comparison of loaded values
    // becomes an if block, which Thymeleaf decides as the Boolean itself;
    // a bare loaded value (Thymeleaf's truthiness of numbers and text) is
    // not understood.
    final class Cond extends Marking {
        final boolean negate;
        Cond(boolean negate) {
            super(negate?"unless":"if",negate?StandardUnlessTagProcessor.PRECEDENCE:StandardIfTagProcessor.PRECEDENCE);
            this.negate=negate;
        }
        protected void doProcess(ITemplateContext ctx,IModel model,AttributeName name,String value,IElementModelStructureHandler sh) {
            Object r=StandardExpressions.getExpressionParser(ctx.getConfiguration()).parseExpression(ctx,value).execute(ctx);
            if (r instanceof Sym s && s.val.kind()==Kind.BOOL) {
                int id=compiler.block(new ReadWitness.ViewPart("if",negate?"unless":"if","",s.val.expr(),List.of(),""));
                wrap(ctx,model,name,compiler.prefix+"L"+id+"X",compiler.prefix+"E"+id+"X");
                return;
            }
            if (r instanceof Sym s) {
                ReadWitness.require(s.val.kind()==Kind.ABSENT,"condition on a loaded value: "+value);
                r=null;
            }
            if (org.thymeleaf.util.EvaluationUtils.evaluateAsBoolean(r)!=negate) {
                model.replace(0,ctx.getModelFactory().removeAttribute((IProcessableElementTag)model.get(0),name));
            } else model.reset();
        }
    }

    final class Dialect extends org.thymeleaf.dialect.AbstractProcessorDialect {
        Dialect() { super("jago","th",0); }
        public Set<IProcessor> getProcessors(String prefix) { return Set.of(new Each(),new Cond(false),new Cond(true)); }
    }
}
