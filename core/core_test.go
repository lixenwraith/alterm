package core

import (
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

var update = flag.Bool("update", false, "write the generated part of altcore.h anew")

// ctypes is Go's types as the header has them, a rune the word it is in a cell
var ctypes = map[string]string{"int": "int32_t", "int32": "int32_t", "rune": "uint32_t", "uint8": "uint8_t", "byte": "uint8_t",
	"uint16": "uint16_t", "uint32": "uint32_t", "uint64": "uint64_t", "bool": "int32_t"}

// ctype is t as the header has it: one of the boundary's structs, or a type of ctypes
func ctype(t types.Type) string {
	if _, ok := t.Underlying().(*types.Struct); ok {
		return "struct core_" + snake(types.Unalias(t).(*types.Named).Obj().Name())
	}
	return ctypes[t.Underlying().String()]
}

// snake is a Go name's words in small letters with a _ between: a word starts at a capital
// after a small letter or a digit, and at an acronym's last before a small letter
func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) && (!unicode.IsUpper(rune(name[i-1])) || i+1 < len(name) && unicode.IsLower(rune(name[i+1]))) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// comment is c as C has it, nothing where there is none, each line past its first behind next
func comment(c *ast.CommentGroup, before, next, after string) string {
	if c == nil {
		return ""
	}
	return before + "/* " + strings.ReplaceAll(strings.TrimSpace(c.Text()), "\n", next+" * ") + " */" + after
}

// generated is the part of the header written from Go as it is declared, comments and
// all: the structs and constants this package exports, and a cell's attributes, terminal's
func generated(t *testing.T, fset *token.FileSet, pkg *types.Package) string {
	attr := pkg.Scope().Lookup("Cell").Type().Underlying().(*types.Struct).Field(3).Type().(*types.Named).Obj()
	b := "/* BEGIN GENERATED: go test ./core -update writes it from Go, whose names its comments have */\n"
	for _, from := range []types.Object{pkg.Scope().Lookup("Core"), attr} {
		file, err := parser.ParseFile(token.NewFileSet(), fset.Position(from.Pos()).Filename, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		of := map[string]*ast.CommentGroup{} // a type's comment, which its constants take where they have none
		for _, d := range file.Decls {
			group, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			doc, lines := group.Doc, ""
			for _, spec := range group.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					of[spec.Name.Name] = doc
					if s, ok := from.Pkg().Scope().Lookup(spec.Name.Name).Type().Underlying().(*types.Struct); ok && spec.Name.IsExported() && from != attr {
						lines += structure(spec, s)
					}
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						c, ok := from.Pkg().Scope().Lookup(name.Name).(*types.Const)
						if !ok || !c.Exported() || from == attr && c.Type() != attr.Type() {
							continue
						}
						n, _ := constant.Int64Val(constant.ToInt(c.Val()))
						value, named := fmt.Sprint(n), ""
						if bits, ok := c.Type().(*types.Named); ok {
							named = bits.Obj().Name()
						}
						if named != "" || c.Type().String() == "rune" {
							value = fmt.Sprintf("0x%X", n)
						}
						if doc == nil {
							doc = of[named]
						}
						lines += "#define CORE_" + strings.ToUpper(snake(name.Name)) + " " + value + comment(spec.Comment, " ", "", "") + "\n"
					}
				}
			}
			if lines != "" {
				b += "\n" + comment(doc, "", "\n", "\n") + lines
			}
		}
	}
	return b + "/* END GENERATED */"
}

// structure is s in C, by the lines and the comments it is declared with where that is here
func structure(spec *ast.TypeSpec, s *types.Struct) string {
	b := "struct core_" + snake(spec.Name.Name) + " {\n"
	of, lines := map[string]types.Type{}, []*ast.Field(nil)
	for f := range s.Fields() {
		of[f.Name()] = f.Type().Underlying()
		lines = append(lines, &ast.Field{Names: []*ast.Ident{{Name: f.Name()}}})
	}
	if here, ok := spec.Type.(*ast.StructType); ok {
		lines = here.Fields.List
	}
	for _, f := range lines {
		kind, after := ctypes[of[f.Names[0].Name].String()], ""
		if color, ok := of[f.Names[0].Name].(*types.Struct); ok {
			kind, after = "uint8_t", fmt.Sprintf("[%d]", color.NumFields())
		}
		var names []string
		for _, n := range f.Names {
			names = append(names, snake(n.Name)+after)
		}
		b += comment(f.Doc, "\t", "\n\t", "\n") + "\t" + kind + " " + strings.Join(names, ", ") + ";" + comment(f.Comment, " ", "", "") + "\n"
	}
	return b + "};\n"
}

// prototype is the C function of a method of Core, its parameters' names left out: p is
// what the core reads, behind it how much; dst the caller's memory, last where it is bytes, which may be more
// than it has room for; a State, or what comes beside a length, goes where a pointer says
func prototype(m *types.Func) string {
	params, last, result := []string{"struct core *"}, []string(nil), ""
	for p := range m.Signature().Params().Variables() {
		s, ok := p.Type().(*types.Slice)
		switch {
		case !ok:
			params = append(params, ctype(p.Type()))
		case p.Name() == "p":
			params = append(params, "const "+ctype(s.Elem())+" *", "size_t")
		case ctype(s.Elem()) != "uint8_t":
			params = append(params, ctype(s.Elem())+" *")
		default:
			last, result = []string{"uint8_t *", "size_t"}, "size_t"
		}
	}
	params = append(params, last...)
	for r := range m.Signature().Results().Variables() {
		switch c := ctype(r.Type()); {
		case c == "": // dst again
		case result != "" || strings.HasPrefix(c, "struct"):
			params = append(params, c+" *")
		case r.Type().String() == "int":
			result = "uint32_t" // a count
		default:
			result = c
		}
	}
	if result == "" {
		result = "void"
	}
	return result + " core_" + snake(m.Name()) + "(" + strings.Join(params, ", ") + ")"
}

// The header is this package in C: its constants, a cell's attributes and its structs as
// they are declared, and a function for each call of Core, with none left out or over
func TestTheHeaderIsThePackageInC(t *testing.T) {
	fset := token.NewFileSet()
	pkg, err := importer.ForCompiler(fset, "source", nil).Import("github.com/lixenwraith/alterm/core")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile("altcore.h")
	if err != nil {
		t.Fatal(err)
	}
	was := string(file)
	now := regexp.MustCompile(`(?s)/\* BEGIN GENERATED.*/\* END GENERATED \*/`).ReplaceAllLiteralString(was, generated(t, fset, pkg))
	if *update {
		if err := os.WriteFile("altcore.h", []byte(now), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if now != was {
		t.Error("altcore.h is not what the package makes it: go test ./core -update writes it")
	}

	want := map[string]bool{"uint32_t core_abi()": true, "struct core *core_new(int32_t, int32_t, int32_t)": true, "void core_free(struct core *)": true}
	for m := range pkg.Scope().Lookup("Core").Type().Underlying().(*types.Interface).Methods() {
		want[prototype(m)] = true
	}
	for _, m := range regexp.MustCompile(`(?m)^(\w[\w *]*core_\w+)\((.*)\);`).FindAllStringSubmatch(now, -1) {
		params := strings.Split(m[2], ", ")
		for i, p := range params { // less its name
			params[i] = strings.TrimSpace(strings.TrimRightFunc(p, func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }))
		}
		if got := m[1] + "(" + strings.Join(params, ", ") + ")"; !want[got] {
			t.Errorf("altcore.h has %s, which is no call of Core's in C", got)
		} else {
			delete(want, got)
		}
	}
	for m := range want {
		t.Errorf("altcore.h lacks %s", m)
	}
}

// A C compiler lays the header's structs out as Go does its own: a cell, an extra and a
// state cross as they lie
func TestCLaysTheStructsOutAsGoDoes(t *testing.T) {
	out, err := exec.Command("go", "env", "CC").Output()
	cc := strings.Fields(string(out))
	if err != nil || len(cc) == 0 {
		t.Skip("go env CC names no compiler")
	}
	if _, err := exec.LookPath(cc[0]); err != nil {
		t.Skip(err)
	}
	says, want := "", ""
	for _, s := range []reflect.Type{reflect.TypeFor[Cell](), reflect.TypeFor[Extra](), reflect.TypeFor[Mark](), reflect.TypeFor[Place](), reflect.TypeFor[Edit](), reflect.TypeFor[State]()} {
		name := "struct core_" + snake(s.Name())
		says += fmt.Sprintf("\tprintf(\"%s %%zu\\n\", sizeof(%s));\n", name, name)
		want += fmt.Sprintf("%s %d\n", name, s.Size())
		for i := range s.NumField() {
			f := snake(s.Field(i).Name)
			says += fmt.Sprintf("\tprintf(\"%s at %%zu of %%zu\\n\", offsetof(%s, %s), sizeof(((%s *)0)->%s));\n", f, name, f, name, f)
			want += fmt.Sprintf("%s at %d of %d\n", f, s.Field(i).Offset, s.Field(i).Type.Size())
		}
	}
	src, exe := filepath.Join(t.TempDir(), "layout.c"), filepath.Join(t.TempDir(), "layout")
	program := "#include <stdio.h>\n#include \"altcore.h\"\n\nint main(void) {\n" + says + "\treturn 0;\n}\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc[0], append(cc[1:], "-std=c99", "-pedantic", "-Wall", "-Wextra", "-Werror", "-I.", "-o", exe, src)...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, err := exec.Command(exe).CombinedOutput(); err != nil || string(got) != want {
		t.Errorf("C has, %v,\n%s\nand Go\n%s", err, got, want)
	}
}
