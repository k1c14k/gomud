package main

import (
	"flag"
	"fmt"
	"goMud/internal/gmsl/compiler"
	"goMud/internal/gmsl/lexer"
	"goMud/internal/gmsl/parser"
	"os"

	"github.com/sirupsen/logrus"
)

func compileFile(source string) (string, error) {
	b, err := os.ReadFile(source)
	if err != nil {
		return "", fmt.Errorf("error reading file: %w", err)
	}

	l := lexer.NewLexer(string(b))

	p := parser.NewParser(l)
	ast, err := p.Parse()
	if err != nil {
		return "", fmt.Errorf("error parsing file: %w", err)
	}
	aout, err := compiler.NewCompiler(ast).CompileWithError()
	if err != nil {
		return "", fmt.Errorf("error compiling file: %w", err)
	}
	return fmt.Sprint(aout), nil
}

func main() {
	source := flag.String("source", "", "Path to the source file")
	flag.Parse()

	out, err := compileFile(*source)
	if err != nil {
		logrus.Error(err)
		os.Exit(1)
	}
	fmt.Println(out)
}
