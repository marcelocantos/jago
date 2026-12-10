package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

func reviewRoot() string {
	return filepath.Join("docs", "reviews", "rt-web")
}

func loadProperties(profile string) (func(string) (string, bool), error) {
	props := map[string]string{}
	dir := filepath.Join(reviewRoot(), "app", "src", "main", "resources")
	files := []string{"application.properties"}
	if profile != "default" {
		files = append(files, "application-"+profile+".properties")
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) && name != "application.properties" {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if ok {
				props[k] = v
			}
		}
	}
	return func(key string) (string, bool) {
		v, ok := props[key]
		return v, ok
	}, nil
}

func accessors() *witness.Accessors {
	return &witness.Accessors{
		Beans: map[string]*witness.BeanAccessors{
			"review.dto.Form":         jt.Bean[Form](nil, nil),
			"review.dto.Child":        jt.Bean[Child](nil, nil),
			"review.dto.Item":         jt.Bean[Item](nil, nil),
			"review.dto.Pair":         jt.Bean[Pair](nil, nil),
			"review.json.Nums":        jt.Bean[Nums](nil, nil),
			"review.json.Ordered":     jt.Bean[Ordered](nil, nil),
			"review.json.Node":        jt.Bean[Node](nil, nil),
			"review.json.When":        jt.Bean[When](nil, nil),
			"review.json.PointRec":    jt.Bean[PointRec](nil, nil),
			"review.json.Poly":        jt.Bean[Poly](nil, nil),
			"review.json.Poly$Circle": jt.Bean[Circle](nil, nil),
			"review.json.Poly$Square": jt.Bean[Square](nil, nil),
			"review.json.Bag":         jt.Bean[Bag](nil, nil),
		},
		Enums: map[string]*witness.EnumAccessors{
			"review.dto.Color": {
				GoType:    reflect.TypeOf(colorRed),
				Constants: colorConstants(),
				Factory: func(name string) any {
					if c, ok := colorConstants()[name]; ok {
						return c
					}
					return nil
				},
			},
		},
	}
}

var skuPattern = regexp.MustCompile(`^[A-Z]{2}-\d{3}$`)

func skuValidator(_ any, value any, context *web.ConstraintValidatorContext) bool {
	s, _ := value.(string)
	if s == "" || s == web.NullString {
		return true
	}
	if s == "BAD" {
		context.DisableDefaultConstraintViolation()
		context.BuildConstraintViolationWithTemplate("code is bad").AddConstraintViolation()
		return false
	}
	return skuPattern.MatchString(s)
}

func customValidators(class string) web.CustomValidator {
	if class == "review.dto.SkuValidator" {
		return skuValidator
	}
	return nil
}

// builtApp is one profile's Go application and the reasons routes were
// left unconverted.
type builtApp struct {
	app     *web.App
	world   *webtest.World
	refused map[string]error
	notes   []string
}

func buildProfile(dir, boot string) (*builtApp, error) {
	profile := filepath.Base(dir)
	get, err := loadProperties(profile)
	if err != nil {
		return nil, err
	}
	jdk := jt.JDK()
	acc := accessors()
	dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
	if err != nil {
		return nil, err
	}
	built, err := witness.Build(dump, jdk, acc)
	if err != nil {
		return nil, fmt.Errorf("witness.Build: %w", err)
	}
	mapper, err := json.NewMapper(built.Config)
	if err != nil {
		return nil, fmt.Errorf("json.NewMapper: %w", err)
	}
	vdump, err := web.LoadValidationDump(filepath.Join(dir, "witness-validation.json"))
	if err != nil {
		return nil, err
	}
	getter := func(class, property string) func(bean any) any {
		bean := acc.Beans[class]
		if bean == nil || property == "" {
			return nil
		}
		goType := bean.GoType
		if goType.Kind() == reflect.Pointer {
			goType = goType.Elem()
		}
		field, ok := goType.FieldByName(strings.ToUpper(property[:1]) + property[1:])
		if !ok {
			return nil
		}
		return func(b any) any { return reflect.ValueOf(b).Elem().FieldByIndex(field.Index).Interface() }
	}
	vargs := &web.ValidatorArgs{JDK: jdk, Getter: getter, Custom: customValidators}
	var notes []string
	validators := map[string]*web.Validator{}
	for {
		v, err := web.BuildValidators(vdump, vargs)
		if err == nil {
			validators = v
			break
		}
		notes = append(notes, err.Error())
		dropped := false
		for class := range vdump.Types {
			if strings.Contains(err.Error(), class) {
				delete(vdump.Types, class)
				dropped = true
				break
			}
		}
		if !dropped {
			return nil, fmt.Errorf("validators: %w", err)
		}
	}
	mvc, err := web.LoadMVCDump(filepath.Join(dir, "witness-mvc.json"))
	if err != nil {
		return nil, err
	}
	cfg, err := web.ConfigFromProperties(boot, get)
	if err != nil {
		return nil, fmt.Errorf("ConfigFromProperties: %w", err)
	}
	cfg.JSON = mapper
	cfg.Java = reviewJava()
	cfg.ResponseStatus = reviewStatus
	world := &webtest.World{
		JDK: jdk, Type: func(java string) *json.Type { return built.Types[java] },
		Validators: validators, ValidatorArgs: vargs,
		Enums: map[string]map[string]any{"review.dto.Color": colorConstants()},
		Arrays: map[string]func([]any) any{
			"byte": func(elems []any) any {
				out := make([]int8, len(elems))
				for i, e := range elems {
					out[i] = e.(int8)
				}
				return out
			},
		},
		Methods: reviewMethods(), Handlers: reviewHandlers(), InstanceOf: instanceOf,
	}
	fillStubs(world, mvc)
	cfg.Advice = world.Advice(mvc)
	app, err := web.New(cfg)
	if err != nil {
		return nil, err
	}
	world.Register(app, mvc)
	return &builtApp{app: app, world: world, refused: world.Refused, notes: notes}, nil
}

func fillStubs(w *webtest.World, mvc *web.MVCDump) {
	if w.Methods == nil {
		w.Methods = map[string]webtest.Method{}
	}
	if w.Handlers == nil {
		w.Handlers = map[string]webtest.Handler{}
	}
	stub := func(key string) {
		if w.Methods[key] == nil {
			k := key
			w.Methods[k] = func(*web.Ctx, []any) any { panic("review stub " + k) }
		}
	}
	hstub := func(key string) {
		if w.Handlers[key] == nil {
			k := key
			w.Handlers[k] = func(*web.Ctx, any) any { panic("review handler stub " + k) }
		}
	}
	for i := range mvc.Routes {
		stub(webtest.Key(mvc.Routes[i].Method))
	}
	for _, hs := range mvc.Controllers {
		for i := range hs {
			hstub(webtest.Key(hs[i].Method))
		}
	}
	for i := range mvc.Advice {
		for j := range mvc.Advice[i].Handlers {
			hstub(webtest.Key(mvc.Advice[i].Handlers[j].Method))
		}
	}
}
