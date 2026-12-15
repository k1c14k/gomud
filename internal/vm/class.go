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
	name    string
	methods map[string]Method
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
	aOut := compiler.NewCompiler(ast).Compile()

	return &Class{name: name, methods: NewMethodsFromAssembly(aOut)}, nil
}

func NewEmptyClass(name string) *Class {
	return &Class{name: name, methods: make(map[string]Method)}
}

func (c *Class) RegisterInternalMethod(name string, argumentCount int, returnValueCount int, handle MethodHandler) {
	c.methods[name] = &internalMethod{argumentCount, returnValueCount, handle}

}

func (c *Class) String() string {
	buff := bytes.NewBufferString("Class[")
	buff.WriteString(c.name)
	buff.WriteString(", methods=")
	buff.WriteString(strconv.Itoa(len(c.methods)))
	buff.WriteString("]")
	return buff.String()
}
