// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// A compiled subset of the Spring Expression Language, as security
// annotations and access rules use it:
//
//	hasRole('A') hasAnyRole('A','B') hasAuthority('a') hasAnyAuthority('a','b')
//	isAuthenticated() isAnonymous() isFullyAuthenticated() isRememberMe()
//	permitAll denyAll permitAll() denyAll() true false null
//	and or not  && || !  ( )
//	== != < > <= >=   (and eq ne lt gt le ge)
//	'text' "text" 12 3.5
//	authentication  authentication.name  authentication.principal[.property...]
//	principal[.property...]
//	#argument[.property...]   returnObject[.property...]   (method security)
//	@bean.method(arguments)   @bean.property                 (method security)
//	hasRole(@bean.property)   hasAuthority(#argument)        (method security)
//
// Anything else is refused when the expression is compiled, naming the
// construct: it is never evaluated approximately.

// ExpressionError is the refusal of an expression.
type ExpressionError struct {
	Expression string
	// Construct is what the subset does not cover.
	Construct string
}

func (e *ExpressionError) Error() string {
	return "security: expression " + strconv.Quote(e.Expression) + ": not in the supported subset: " + e.Construct
}

type exprKind int

const (
	exprOr exprKind = iota
	exprAnd
	exprNot
	exprCompare
	exprLiteral  // value
	exprFunction // name, args (literal strings)
	exprAuthentication
	exprPrincipal
	exprVariable // name: the whole dotted path after '#', or "returnObject[.path]"
	exprProperty // operand, name
	exprBean     // bean, method, args
)

type exprNode struct {
	kind     exprKind
	op       string
	name     string
	value    any
	strings  []string
	operands []*exprNode
}

// Expression is a compiled expression.
type Expression struct {
	source string
	root   *exprNode
	args   ExpressionArgs
	paths  []string
	beans  []BeanCall
}

// BeanCall is one @bean.method(...) call of an expression.
type BeanCall struct {
	Bean, Method string
	Arguments    int
}

// ExpressionArgs say what the generated code can supply to an
// expression at evaluation time.
type ExpressionArgs struct {
	// Method allows the method-security forms: #argument and @bean.
	Method bool
	// ReturnObject allows returnObject (@PostAuthorize).
	ReturnObject bool
	// Beans calls a method of a bean for @bean.method(arguments); nil
	// refuses such calls.
	Beans func(th *java.Thread, bean, method string, arguments []any) any
	// Properties reads a property of an application object, for
	// principal.property paths beyond the ones UserDetails has; nil
	// refuses them. The second result is false when the object has no
	// such property.
	Properties func(target any, property string) (any, bool)
}

// CompileExpression parses an expression and checks it against the
// supported subset.
func CompileExpression(source string, args *ExpressionArgs) (*Expression, error) {
	e := &Expression{source: source}
	if args != nil {
		e.args = *args
	}
	p := &exprParser{expr: e, tokens: nil}
	if err := p.tokenize(); err != nil {
		return nil, err
	}
	root, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.tokens) {
		return nil, p.fail("unexpected " + strconv.Quote(p.tokens[p.pos].text))
	}
	e.root = root
	return e, nil
}

// VariablePaths lists the '#argument.path' and 'returnObject.path'
// values the expression reads: what the generated proxy must supply.
func (e *Expression) VariablePaths() []string { return append([]string{}, e.paths...) }

// BeanCalls lists the @bean.method calls of the expression.
func (e *Expression) BeanCalls() []BeanCall { return append([]BeanCall{}, e.beans...) }

type exprToken struct {
	kind string // "ident", "string", "number", "op"
	text string
}

type exprParser struct {
	expr   *Expression
	tokens []exprToken
	pos    int
}

func (p *exprParser) fail(construct string) error {
	return &ExpressionError{Expression: p.expr.source, Construct: construct}
}

func (p *exprParser) tokenize() error {
	s := p.expr.source
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '\'' || c == '"':
			var b strings.Builder
			j := i + 1
			for ; ; j++ {
				if j >= len(s) {
					return p.fail("an unterminated string literal")
				}
				if s[j] == c {
					if j+1 < len(s) && s[j+1] == c {
						b.WriteByte(c)
						j++
						continue
					}
					break
				}
				b.WriteByte(s[j])
			}
			p.tokens = append(p.tokens, exprToken{"string", b.String()})
			i = j + 1
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.' && j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9') {
				j++
			}
			if j < len(s) && (isIdentChar(s[j])) {
				return p.fail("the number literal form at " + strconv.Quote(s[i:]))
			}
			p.tokens = append(p.tokens, exprToken{"number", s[i:j]})
			i = j
		case isIdentStart(c):
			j := i
			for j < len(s) && isIdentChar(s[j]) {
				j++
			}
			p.tokens = append(p.tokens, exprToken{"ident", s[i:j]})
			i = j
		default:
			for _, op := range []string{"&&", "||", "==", "!=", "<=", ">=", "(", ")", "!", "<", ">", ",", ".", "#", "@"} {
				if strings.HasPrefix(s[i:], op) {
					p.tokens = append(p.tokens, exprToken{"op", op})
					i += len(op)
					goto next
				}
			}
			return p.fail("the character " + strconv.Quote(string(c)))
		next:
		}
	}
	return nil
}

func isIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$'
}

func isIdentChar(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }

func (p *exprParser) peek() *exprToken {
	if p.pos < len(p.tokens) {
		return &p.tokens[p.pos]
	}
	return &exprToken{kind: "end"}
}

func (p *exprParser) isOp(text string) bool {
	t := p.peek()
	return t.kind == "op" && t.text == text
}

func (p *exprParser) isWord(text string) bool {
	t := p.peek()
	return t.kind == "ident" && strings.EqualFold(t.text, text)
}

func (p *exprParser) expectOp(text string) error {
	if !p.isOp(text) {
		return p.fail("expected " + strconv.Quote(text) + " before " + strconv.Quote(p.peek().text))
	}
	p.pos++
	return nil
}

func (p *exprParser) parseOr() (*exprNode, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.isWord("or") || p.isOp("||") {
		p.pos++
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &exprNode{kind: exprOr, operands: []*exprNode{left, right}}
	}
	return left, nil
}

func (p *exprParser) parseAnd() (*exprNode, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.isWord("and") || p.isOp("&&") {
		p.pos++
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = &exprNode{kind: exprAnd, operands: []*exprNode{left, right}}
	}
	return left, nil
}

func (p *exprParser) parseNot() (*exprNode, error) {
	if p.isOp("!") || p.isWord("not") {
		p.pos++
		operand, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &exprNode{kind: exprNot, operands: []*exprNode{operand}}, nil
	}
	return p.parseCompare()
}

var compareWords = map[string]string{"eq": "==", "ne": "!=", "lt": "<", "gt": ">", "le": "<=", "ge": ">="}

func (p *exprParser) parseCompare() (*exprNode, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	op := ""
	t := p.peek()
	switch {
	case t.kind == "op" && (t.text == "==" || t.text == "!=" || t.text == "<" || t.text == ">" || t.text == "<=" || t.text == ">="):
		op = t.text
	case t.kind == "ident" && compareWords[strings.ToLower(t.text)] != "":
		op = compareWords[strings.ToLower(t.text)]
	default:
		return left, nil
	}
	p.pos++
	right, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	return &exprNode{kind: exprCompare, op: op, operands: []*exprNode{left, right}}, nil
}

var noArgFunctions = map[string]bool{
	"isAuthenticated": true, "isAnonymous": true, "isFullyAuthenticated": true, "isRememberMe": true, "permitAll": true, "denyAll": true,
}

var stringArgFunctions = map[string]bool{"hasRole": true, "hasAnyRole": true, "hasAuthority": true, "hasAnyAuthority": true}

func (p *exprParser) parsePrimary() (*exprNode, error) {
	t := p.peek()
	switch {
	case t.kind == "end":
		return nil, p.fail("an incomplete expression")
	case p.isOp("("):
		p.pos++
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if err := p.expectOp(")"); err != nil {
			return nil, err
		}
		return inner, nil
	case t.kind == "string":
		p.pos++
		return &exprNode{kind: exprLiteral, value: t.text}, nil
	case t.kind == "number":
		p.pos++
		if strings.Contains(t.text, ".") {
			f, err := strconv.ParseFloat(t.text, 64)
			if err != nil {
				return nil, p.fail("the number " + t.text)
			}
			return &exprNode{kind: exprLiteral, value: &f}, nil
		}
		n, err := strconv.ParseInt(t.text, 10, 32)
		if err != nil {
			return nil, p.fail("the integer " + t.text + " (out of int range)")
		}
		v := int32(n)
		return &exprNode{kind: exprLiteral, value: &v}, nil
	case p.isOp("#"):
		p.pos++
		return p.parseVariable()
	case p.isOp("@"):
		p.pos++
		return p.parseBean()
	case t.kind == "ident":
		return p.parseName()
	}
	return nil, p.fail("unexpected " + strconv.Quote(t.text))
}

func (p *exprParser) ident() (string, error) {
	t := p.peek()
	if t.kind != "ident" {
		return "", p.fail("expected a name before " + strconv.Quote(t.text))
	}
	p.pos++
	return t.text, nil
}

// dottedPath reads '.name' repetitions; a method call in the path is
// refused.
func (p *exprParser) dottedPath() ([]string, error) {
	var path []string
	for p.isOp(".") {
		p.pos++
		name, err := p.ident()
		if err != nil {
			return nil, err
		}
		if p.isOp("(") {
			return nil, p.fail("the method call ." + name + "(...)")
		}
		path = append(path, name)
	}
	return path, nil
}

func (p *exprParser) parseVariable() (*exprNode, error) {
	name, err := p.ident()
	if err != nil {
		return nil, err
	}
	if !p.expr.args.Method {
		return nil, p.fail("the variable #" + name + " (variables are supported in method security only)")
	}
	if name == "root" || name == "this" {
		return nil, p.fail("#" + name)
	}
	path, err := p.dottedPath()
	if err != nil {
		return nil, err
	}
	full := strings.Join(append([]string{name}, path...), ".")
	p.addPath(full)
	return &exprNode{kind: exprVariable, name: full}, nil
}

func (p *exprParser) addPath(path string) {
	for _, x := range p.expr.paths {
		if x == path {
			return
		}
	}
	p.expr.paths = append(p.expr.paths, path)
}

func (p *exprParser) parseBean() (*exprNode, error) {
	bean, err := p.ident()
	if err != nil {
		return nil, err
	}
	if !p.expr.args.Method {
		return nil, p.fail("the bean reference @" + bean + " (bean references are supported in method security only)")
	}
	if err := p.expectOp("."); err != nil {
		return nil, p.fail("the bean @" + bean + " used as a value")
	}
	member, err := p.ident()
	if err != nil {
		return nil, err
	}
	if !p.isOp("(") {
		// A property or field of a bean, @roles.OWNER_ADMIN: the
		// generated code supplies it like an argument's property, under
		// the path "@roles.OWNER_ADMIN".
		path, err := p.dottedPath()
		if err != nil {
			return nil, err
		}
		full := "@" + strings.Join(append([]string{bean, member}, path...), ".")
		p.addPath(full)
		return &exprNode{kind: exprVariable, name: full}, nil
	}
	if p.expr.args.Beans == nil {
		return nil, p.fail("the bean reference @" + bean + "." + member + "(...) (the generated code supplies no bean dispatcher)")
	}
	p.pos++
	node := &exprNode{kind: exprBean, name: bean, op: member}
	for !p.isOp(")") {
		arg, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		node.operands = append(node.operands, arg)
		if p.isOp(",") {
			p.pos++
			continue
		}
		break
	}
	if err := p.expectOp(")"); err != nil {
		return nil, err
	}
	if p.isOp(".") {
		return nil, p.fail("a property of the result of @" + bean + "." + member + "(...)")
	}
	p.expr.beans = append(p.expr.beans, BeanCall{Bean: bean, Method: member, Arguments: len(node.operands)})
	return node, nil
}

func (p *exprParser) parseName() (*exprNode, error) {
	name, _ := p.ident()
	if p.isOp("(") {
		p.pos++
		switch {
		case noArgFunctions[name]:
			if err := p.expectOp(")"); err != nil {
				return nil, err
			}
			return &exprNode{kind: exprFunction, name: name}, nil
		case stringArgFunctions[name]:
			node := &exprNode{kind: exprFunction, name: name}
			for !p.isOp(")") {
				t := p.peek()
				var arg *exprNode
				switch {
				case t.kind == "string":
					p.pos++
					arg = &exprNode{kind: exprLiteral, value: t.text}
				case p.isOp("#"), p.isOp("@"):
					// A value the generated code supplies: an argument, or
					// a property of a bean.
					var err error
					if arg, err = p.parsePrimary(); err != nil {
						return nil, err
					}
					if arg.kind != exprVariable {
						return nil, p.fail("an argument of " + name + "() that is a bean call")
					}
				default:
					return nil, p.fail("an argument of " + name + "() that is not a string literal, an argument or a bean property")
				}
				node.operands = append(node.operands, arg)
				if p.isOp(",") {
					p.pos++
				}
			}
			p.pos++
			if len(node.operands) == 0 || (name == "hasRole" || name == "hasAuthority") && len(node.operands) != 1 {
				return nil, p.fail(name + "() with " + strconv.Itoa(len(node.operands)) + " arguments")
			}
			return node, nil
		}
		return nil, p.fail("the function " + name + "()")
	}
	switch name {
	case "true", "TRUE", "True":
		v := true
		return &exprNode{kind: exprLiteral, value: &v}, nil
	case "false", "FALSE", "False":
		v := false
		return &exprNode{kind: exprLiteral, value: &v}, nil
	case "null":
		return &exprNode{kind: exprLiteral, value: nil}, nil
	case "permitAll", "denyAll":
		return &exprNode{kind: exprFunction, name: name}, nil
	case "authentication", "principal":
		node := &exprNode{kind: exprAuthentication}
		if name == "principal" {
			node = &exprNode{kind: exprPrincipal}
		}
		path, err := p.dottedPath()
		if err != nil {
			return nil, err
		}
		for i, prop := range path {
			if node.kind == exprAuthentication && i == 0 {
				switch prop {
				case "name", "principal", "authenticated", "credentials", "details":
				default:
					return nil, p.fail("authentication." + prop)
				}
			} else if !builtinProperty(prop) && p.expr.args.Properties == nil {
				return nil, p.fail("the property ." + prop + " of an application object (the generated code supplies no property reader)")
			}
			node = &exprNode{kind: exprProperty, name: prop, operands: []*exprNode{node}}
		}
		return node, nil
	case "returnObject":
		if !p.expr.args.ReturnObject {
			return nil, p.fail("returnObject (it exists in @PostAuthorize only)")
		}
		path, err := p.dottedPath()
		if err != nil {
			return nil, err
		}
		full := strings.Join(append([]string{"returnObject"}, path...), ".")
		p.addPath(full)
		return &exprNode{kind: exprVariable, name: full}, nil
	}
	return nil, p.fail("the name " + name)
}

func builtinProperty(name string) bool {
	switch name {
	case "username", "name", "password", "enabled", "accountNonExpired", "accountNonLocked", "credentialsNonExpired":
		return true
	}
	return false
}

// evaluationFailure is what Spring throws when an expression cannot be
// evaluated: IllegalArgumentException("Failed to evaluate expression '...'").
func (e *Expression) evaluationFailure() *java.IllegalArgumentException {
	return illegalArgument("Failed to evaluate expression '" + e.source + "'")
}

type exprEnv struct {
	th             *java.Thread
	authentication func() Authentication
	variables      func(path string) any
}

// Evaluate evaluates the expression to a boolean, as
// ExpressionUtils.evaluateAsBoolean does. variables supplies the
// values of VariablePaths; it may be nil when there are none.
func (e *Expression) Evaluate(th *java.Thread, authentication func() Authentication, variables func(path string) any) bool {
	v := e.eval(e.root, &exprEnv{th: th, authentication: authentication, variables: variables})
	b, ok := v.(*bool)
	if !ok {
		panic(e.evaluationFailure())
	}
	return *b
}

func boolValue(b bool) any { return &b }

func (e *Expression) truth(n *exprNode, env *exprEnv) bool {
	b, ok := e.eval(n, env).(*bool)
	if !ok {
		panic(e.evaluationFailure())
	}
	return *b
}

func (e *Expression) eval(n *exprNode, env *exprEnv) any {
	switch n.kind {
	case exprOr:
		return boolValue(e.truth(n.operands[0], env) || e.truth(n.operands[1], env))
	case exprAnd:
		return boolValue(e.truth(n.operands[0], env) && e.truth(n.operands[1], env))
	case exprNot:
		return boolValue(!e.truth(n.operands[0], env))
	case exprLiteral:
		return n.value
	case exprFunction:
		return boolValue(e.function(n, env))
	case exprAuthentication:
		return authenticationValue(env.authentication())
	case exprPrincipal:
		return env.authentication().GetPrincipal()
	case exprVariable:
		if env.variables == nil {
			panic(e.evaluationFailure())
		}
		return env.variables(n.name)
	case exprProperty:
		return e.property(e.eval(n.operands[0], env), n.name)
	case exprBean:
		args := make([]any, len(n.operands))
		for i, a := range n.operands {
			args[i] = e.eval(a, env)
		}
		return e.args.Beans(env.th, n.name, n.op, args)
	case exprCompare:
		return boolValue(e.compare(n.op, e.eval(n.operands[0], env), e.eval(n.operands[1], env)))
	}
	panic(e.evaluationFailure())
}

// authenticationValue keeps an Authentication as the value translated
// code would hold: its most-derived object.
func authenticationValue(a Authentication) any {
	if s, ok := a.(java.Selfer); ok {
		return s.Self()
	}
	return a
}

func (e *Expression) function(n *exprNode, env *exprEnv) bool {
	switch n.name {
	case "permitAll":
		return true
	case "denyAll":
		return false
	}
	a := env.authentication()
	switch n.name {
	case "isAuthenticated":
		return isAuthenticated(a)
	case "isAnonymous":
		return isAnonymous(a)
	case "isFullyAuthenticated":
		return isFullyAuthenticated(a)
	case "isRememberMe":
		return isRememberMe(a)
	}
	held := authorityNames(a.GetAuthorities())
	prefix := ""
	if n.name == "hasRole" || n.name == "hasAnyRole" {
		prefix = "ROLE_"
	}
	for _, operand := range n.operands {
		value := e.eval(operand, env)
		if value == nil {
			// A null role or authority matches nothing.
			continue
		}
		want, ok := value.(string)
		if !ok {
			panic(e.evaluationFailure())
		}
		if prefix != "" && !strings.HasPrefix(want, prefix) {
			want = prefix + want
		}
		for _, h := range held {
			if h == want {
				return true
			}
		}
	}
	return false
}

// property is SpEL's property read on a value.
func (e *Expression) property(target any, name string) any {
	if target == nil {
		panic(e.evaluationFailure())
	}
	if a, ok := target.(Authentication); ok {
		switch name {
		case "name":
			return a.GetName()
		case "principal":
			return a.GetPrincipal()
		case "authenticated":
			return boolValue(a.IsAuthenticated())
		case "credentials":
			return a.GetCredentials()
		case "details":
			return a.GetDetails()
		}
	}
	if u, ok := target.(UserDetails); ok {
		switch name {
		case "username":
			return u.GetUsername()
		case "password":
			return java.SAny(u.GetPassword())
		case "enabled":
			return boolValue(UserIsEnabled(u))
		case "accountNonExpired":
			return boolValue(UserIsAccountNonExpired(u))
		case "accountNonLocked":
			return boolValue(UserIsAccountNonLocked(u))
		case "credentialsNonExpired":
			return boolValue(UserIsCredentialsNonExpired(u))
		}
	}
	if e.args.Properties != nil {
		if v, ok := e.args.Properties(target, name); ok {
			return v
		}
	}
	// The object has no such property: SpEL fails to evaluate.
	panic(e.evaluationFailure())
}

func numeric(v any) (float64, bool, bool) {
	switch x := v.(type) {
	case *int32:
		return float64(*x), false, true
	case *int64:
		return float64(*x), false, true
	case *int16:
		return float64(*x), false, true
	case *int8:
		return float64(*x), false, true
	case *float64:
		return *x, true, true
	case *float32:
		return float64(*x), true, true
	}
	return 0, false, false
}

// compare is SpEL's equality and relational operators.
func (e *Expression) compare(op string, left, right any) bool {
	lf, _, lnum := numeric(left)
	rf, _, rnum := numeric(right)
	if op == "==" || op == "!=" {
		var equal bool
		switch {
		case left == nil || right == nil:
			equal = left == nil && right == nil
		case lnum && rnum:
			equal = lf == rf
		default:
			ls, lok := left.(string)
			rs, rok := right.(string)
			if lok && rok {
				equal = ls == rs
			} else {
				equal = java.Equals(left, right)
			}
		}
		return equal == (op == "==")
	}
	var c int
	switch {
	case left == nil && right == nil:
		c = 0
	case left == nil:
		c = -1
	case right == nil:
		c = 1
	case lnum && rnum:
		switch {
		case lf < rf:
			c = -1
		case lf > rf:
			c = 1
		}
	default:
		ls, lok := left.(string)
		rs, rok := right.(string)
		if !lok || !rok {
			panic(e.evaluationFailure())
		}
		c = int(java.StringCompareTo(ls, rs))
	}
	switch op {
	case "<":
		return c < 0
	case ">":
		return c > 0
	case "<=":
		return c <= 0
	}
	return c >= 0
}

// NewWebExpressionAuthorizationManager is
// new WebExpressionAuthorizationManager(expression) and the rule of the
// deprecated access(String). An expression outside the subset panics
// with the refusal, so the chain does not build.
func NewWebExpressionAuthorizationManager(expression string) AuthorizationManager {
	compiled, err := CompileExpression(expression, nil)
	if err != nil {
		panic(&NotImplementedError{Member: err.Error()})
	}
	return AuthorizationManagerFunc(func(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
		return NewAuthorizationDecision(compiled.Evaluate(th, authentication, nil))
	})
}

// MethodRuleArgs are the security annotations of one method, merged
// with its class's as Spring merges them (a method's own annotation
// replaces the class's).
type MethodRuleArgs struct {
	// Method names the method, for messages.
	Method string
	// PreAuthorize and PostAuthorize are the expressions; "" for none.
	PreAuthorize, PostAuthorize string
	// Secured is @Secured's authorities; nil for none.
	Secured []string
	// RolesAllowed is @RolesAllowed's roles; nil for none.
	RolesAllowed []string
	// PermitAll and DenyAll are the JSR-250 annotations.
	PermitAll, DenyAll bool
	// PreFilter and PostFilter are refused when present.
	PreFilter, PostFilter string
	// Beans and Properties are what the generated code can supply to
	// the expressions (ExpressionArgs).
	Beans      func(th *java.Thread, bean, method string, arguments []any) any
	Properties func(target any, property string) (any, bool)
}

// MethodRule is the compiled security of one method: what Spring's
// method interceptors would decide before and after an invocation.
type MethodRule struct {
	args MethodRuleArgs
	pre  *Expression
	post *Expression
}

// NewMethodRule compiles the annotations of a method. It fails for an
// expression outside the supported subset and for the annotations
// this pack does not implement.
func NewMethodRule(args *MethodRuleArgs) (*MethodRule, error) {
	r := &MethodRule{args: *args}
	if args.PreFilter != "" || args.PostFilter != "" {
		return nil, fmt.Errorf("security: %s: @PreFilter and @PostFilter are not implemented", args.Method)
	}
	var err error
	if args.PreAuthorize != "" {
		r.pre, err = CompileExpression(args.PreAuthorize, &ExpressionArgs{Method: true, Beans: args.Beans, Properties: args.Properties})
		if err != nil {
			return nil, fmt.Errorf("%s: @PreAuthorize: %w", args.Method, err)
		}
	}
	if args.PostAuthorize != "" {
		r.post, err = CompileExpression(args.PostAuthorize, &ExpressionArgs{Method: true, ReturnObject: true, Beans: args.Beans, Properties: args.Properties})
		if err != nil {
			return nil, fmt.Errorf("%s: @PostAuthorize: %w", args.Method, err)
		}
	}
	return r, nil
}

// VariablePaths lists the values the generated proxy must supply to
// Before and After.
func (r *MethodRule) VariablePaths() (before, after []string) {
	if r.pre != nil {
		before = r.pre.VariablePaths()
	}
	if r.post != nil {
		after = r.post.VariablePaths()
	}
	return before, after
}

func methodAuthentication(th *java.Thread) func() Authentication {
	return func() Authentication {
		a := currentAuthentication(th)
		if a == nil {
			panic(java.New1((*AuthenticationCredentialsNotFoundException).InitM,
				"An Authentication object was not found in the SecurityContext"))
		}
		return a
	}
}

func denyMethod() {
	panic(newAuthorizationDenied("Access Denied"))
}

// Before is what runs before the method: @PreAuthorize, @Secured and
// the JSR-250 annotations, in Spring's interceptor order. It panics
// with AuthorizationDeniedException when access is denied.
func (r *MethodRule) Before(th *java.Thread, variables func(path string) any) {
	authentication := methodAuthentication(th)
	if r.pre != nil && !r.pre.Evaluate(th, authentication, variables) {
		denyMethod()
	}
	if r.args.Secured != nil && !hasAnyAuthorityName(authentication(), r.args.Secured) {
		denyMethod()
	}
	switch {
	case r.args.DenyAll:
		denyMethod()
	case r.args.PermitAll:
	case r.args.RolesAllowed != nil:
		roles := make([]string, len(r.args.RolesAllowed))
		for i, role := range r.args.RolesAllowed {
			roles[i] = "ROLE_" + role
		}
		if !hasAnyAuthorityName(authentication(), roles) {
			denyMethod()
		}
	}
}

// After is what runs after the method returned: @PostAuthorize.
func (r *MethodRule) After(th *java.Thread, variables func(path string) any) {
	if r.post != nil && !r.post.Evaluate(th, methodAuthentication(th), variables) {
		denyMethod()
	}
}
