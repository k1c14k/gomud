package vm

import (
	"bytes"
	"fmt"
	"goMud/internal/config"
	"goMud/internal/gmsl/compiler"
	"goMud/internal/gmsl/lexer"
	"goMud/internal/gmsl/parser"
	"os"
	"path/filepath"
	"strconv"

	"github.com/sirupsen/logrus"
)

type Class struct {
	name          string
	methods       map[string]Method
	hasInitFields bool
}

func (c *Class) GetName() string {
	return c.name
}

func (c *Class) GetMethod(name string) Method {
	return c.methods[name]
}

func newClass(name string) (*Class, error) {
	return newClassFromPath(config.GetConfig().MudlibConfig.MudlibPath, name)
}

func newClassFromPath(mudlibPath string, name string) (*Class, error) {
	logrus.Debug("Loading class", name)

	path := filepath.Join(mudlibPath, name+".gms")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("error reading class %q (%s): %w", name, path, err)
	}

	l := lexer.NewLexer(string(b))
	p := parser.NewParser(l)
	ast, err := p.Parse()
	if err != nil {
		return nil, fmt.Errorf("error parsing class %q (%s): %w", name, path, err)
	}
	aOut, err := compiler.NewCompiler(ast).CompileWithError()
	if err != nil {
		return nil, fmt.Errorf("error compiling class %q (%s): %w", name, path, err)
	}

	methods, err := NewMethodsFromAssemblySafe(aOut)
	if err != nil {
		return nil, fmt.Errorf("error linking class %q (%s): %w", name, path, err)
	}
	_, hasInitFields := methods["__init_fields__"]

	return &Class{
		name:          name,
		methods:       methods,
		hasInitFields: hasInitFields,
	}, nil
}

func NewEmptyClass(name string) *Class {
	return &Class{name: name, methods: make(map[string]Method)}
}

func (c *Class) RegisterInternalMethod(name string, argumentCount int, returnValueCount int, handle MethodHandler) {
	c.methods[name] = &internalMethod{
		argumentCount:    argumentCount,
		returnValueCount: returnValueCount,
		handle:           handle,
	}
}

// RegisterVariadicMethod registers an internal method that accepts any number of arguments.
func (c *Class) RegisterVariadicMethod(name string, returnValueCount int, handle MethodHandler) {
	c.methods[name] = &internalMethod{
		argumentCount:    -1,
		returnValueCount: returnValueCount,
		handle:           handle,
	}
}

func (c *Class) String() string {
	buff := bytes.NewBufferString("Class[")
	buff.WriteString(c.name)
	buff.WriteString(", methods=")
	buff.WriteString(strconv.Itoa(len(c.methods)))
	buff.WriteString("]")
	return buff.String()
}
