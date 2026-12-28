package foundation_test

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const allowedRequirement = "github.com/google/go-cmp"

// goMod is what the rules need from the go.mod of the core: its module path
// and the path of every module it requires.
type goMod struct {
	module   string
	requires []string
}

func readGoMod(t *testing.T) goMod {
	t.Helper()

	content, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}

	var mod goMod
	inRequireBlock := false
	for line := range strings.SplitSeq(string(content), "\n") {
		if comment := strings.Index(line, "//"); comment >= 0 {
			line = line[:comment]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch {
		case inRequireBlock:
			if fields[0] == ")" {
				inRequireBlock = false
				continue
			}
			mod.requires = append(mod.requires, strings.Trim(fields[0], `"`))
		case fields[0] == "module" && len(fields) > 1:
			mod.module = strings.Trim(fields[1], `"`)
		case fields[0] == "require(" || (fields[0] == "require" && len(fields) > 1 && fields[1] == "("):
			inRequireBlock = true
		case fields[0] == "require" && len(fields) > 1:
			mod.requires = append(mod.requires, strings.Trim(fields[1], `"`))
		}
	}

	if mod.module == "" {
		t.Fatalf("go.mod declares no module path: the reading of go.mod is broken")
	}

	return mod
}

// isModuleRoot reports whether dir holds a go.mod of its own.
func isModuleRoot(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}

// inNestedModule reports whether the directory rel, relative to the root of
// the core, lies in another module of the repository.
func inNestedModule(rel string) bool {
	dir := "."
	for element := range strings.SplitSeq(rel, "/") {
		dir = filepath.Join(dir, element)
		if isModuleRoot(dir) {
			return true
		}
	}

	return false
}

// dddDirs returns the directories of the packages ddd and dddtest, relative
// to the root of the core.
func dddDirs() []string {
	return []string{"ddd", "ddd/dddtest"}
}

// goFilesIn returns the path of every .go file directly in dir, test files
// included only when withTests is set. Subdirectories, such as testdata, are
// not entered.
func goFilesIn(t *testing.T, dir string, withTests bool) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}

	var files []string
	for _, entry := range entries {
		name := entry.Name()
		isGo := !entry.IsDir() && strings.HasSuffix(name, ".go")
		if isGo && (withTests || !strings.HasSuffix(name, "_test.go")) {
			files = append(files, filepath.Join(dir, name))
		}
	}

	return files
}

// importsOf returns the import paths of the Go file.
func importsOf(t *testing.T, file string) []string {
	t.Helper()

	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}

	imports := make([]string, 0, len(parsed.Imports))
	for _, spec := range parsed.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("%s: import path %s: %v", file, spec.Path.Value, err)
		}
		imports = append(imports, imported)
	}

	return imports
}

// inModule reports whether imported is a package of the module with the
// given path, and not of a module nested in it.
func inModule(imported, module string) bool {
	if imported == module {
		return true
	}

	rel, ok := strings.CutPrefix(imported, module+"/")

	return ok && !inNestedModule(path.Clean(rel))
}

// inStandardLibrary reports whether imported is a package of the Go standard
// library: the first element of its path has no dot.
func inStandardLibrary(imported string) bool {
	first, _, _ := strings.Cut(imported, "/")

	return !strings.Contains(first, ".")
}

// suppressionDirectives returns the texts that make a comment silence a lint
// finding, for golangci-lint, staticcheck and gosec. Each one is assembled
// from two halves so that no line of this file holds a whole directive.
func suppressionDirectives() []string {
	return []string{
		"no" + "lint",
		"lint:" + "ignore",
		"lint:" + "file-ignore",
		"#no" + "sec",
	}
}

// suppressionIn returns the first suppression directive that text holds, and
// whether it holds one. The match is on the bare word, wherever it stands, so
// that neither a space after the comment marker nor a directive placed after
// other words escapes it.
func suppressionIn(text string) (string, bool) {
	for _, directive := range suppressionDirectives() {
		if strings.Contains(text, directive) {
			return directive, true
		}
	}

	return "", false
}

// suppression is a line of a Go file that holds a suppression directive.
type suppression struct {
	line      int
	directive string
}

// suppressionsIn returns the suppression directives of the Go file. Only the
// comments are searched when the file parses, so a string literal may spell a
// directive. A file that does not parse, such as a fixture meant not to
// compile, has every line searched whole instead of being left out.
func suppressionsIn(t *testing.T, file string) []suppression {
	t.Helper()

	var found []suppression

	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if err != nil {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}

		for index, line := range strings.Split(string(content), "\n") {
			if directive, ok := suppressionIn(line); ok {
				found = append(found, suppression{line: index + 1, directive: directive})
			}
		}

		return found
	}

	for _, group := range parsed.Comments {
		for _, comment := range group.List {
			first := fset.Position(comment.Pos()).Line

			for index, line := range strings.Split(comment.Text, "\n") {
				if directive, ok := suppressionIn(line); ok {
					found = append(found, suppression{line: first + index, directive: directive})
				}
			}
		}
	}

	return found
}

// dddExamples is the file that holds the examples of ddd, relative to the
// root of the core.
const dddExamples = "ddd/example_test.go"

// parseGoFile returns the Go file parsed whole, with its comments.
func parseGoFile(t *testing.T, file string) *ast.File {
	t.Helper()

	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}

	return parsed
}

// hasOutput reports whether the file declares the example Example<name>
// with an output comment, which is what makes go test run it and compare
// what it prints.
func hasOutput(file *ast.File, name string) bool {
	for _, example := range doc.Examples(file) {
		if example.Name == name {
			return example.Output != "" || example.EmptyOutput
		}
	}

	return false
}

// exampleOutput returns the output comment of the example of the given name
// in file, without the "Example" prefix, or "" when it has none.
func exampleOutput(file *ast.File, name string) string {
	for _, example := range doc.Examples(file) {
		if example.Name == name {
			return example.Output
		}
	}

	return ""
}

// runnableExamples returns, sorted, the functions of file named in wanted
// that go test runs as examples: they take no parameters, return no results
// and carry an output comment. It reports each named function that falls
// short.
func runnableExamples(t *testing.T, file *ast.File, wanted []string) []string {
	t.Helper()

	var runnable []string
	for _, declaration := range file.Decls {
		function, isFunc := declaration.(*ast.FuncDecl)
		if !isFunc || function.Recv != nil || !slices.Contains(wanted, function.Name.Name) {
			continue
		}
		if function.Type.Params.NumFields() != 0 || function.Type.Results.NumFields() != 0 {
			t.Errorf("%s takes parameters or returns results, so it is no example", function.Name.Name)
			continue
		}
		if !hasOutput(file, strings.TrimPrefix(function.Name.Name, "Example")) {
			t.Errorf("%s has no output comment, so go test does not run it", function.Name.Name)
			continue
		}
		runnable = append(runnable, function.Name.Name)
	}
	slices.Sort(runnable)

	return runnable
}

// calledName returns the name a call is made by: "ddd.On" for a function of
// the package ddd, and the bare name for any other function or method, such
// as "Record" for aggregate.Record. Explicit type arguments are kept as
// "[...]", so that ddd.On[E, P] is not taken for ddd.On.
func calledName(fun ast.Expr) string {
	switch called := fun.(type) {
	case *ast.Ident:
		return called.Name
	case *ast.SelectorExpr:
		return dddQualifier(called.X) + called.Sel.Name
	case *ast.IndexExpr:
		return calledName(called.X) + "[...]"
	case *ast.IndexListExpr:
		return calledName(called.X) + "[...]"
	default:
		return ""
	}
}

// dddQualifier returns "ddd." when x is the identifier ddd, and the empty
// string otherwise.
func dddQualifier(x ast.Expr) string {
	if ident, ok := x.(*ast.Ident); ok && ident.Name == "ddd" {
		return "ddd."
	}

	return ""
}

// exampleUse is what an example does, in its own body and in the functions
// and methods of its file that it calls, directly or not.
type exampleUse struct {
	funcs      map[string][]*ast.FuncDecl
	types      map[string]ast.Expr
	visited    map[*ast.FuncDecl]bool
	calls      map[string]int
	assertions int
	// typedRecorders counts the methods called that return the result of
	// Record as a ddd.Event[E], on a struct that embeds ddd.Aggregate[E],
	// where E is a sealed interface of event payloads.
	typedRecorders int
}

// useOf returns what the function named name does in file. It visits
// nothing when the file declares no such function.
func useOf(file *ast.File, name string) *exampleUse {
	use := &exampleUse{
		funcs:   map[string][]*ast.FuncDecl{},
		types:   map[string]ast.Expr{},
		visited: map[*ast.FuncDecl]bool{},
		calls:   map[string]int{},
	}

	ast.Inspect(file, use.declare)
	use.follow(name)

	return use
}

// declare indexes the functions, the methods and the types of the file by
// name.
func (u *exampleUse) declare(node ast.Node) bool {
	switch declared := node.(type) {
	case *ast.FuncDecl:
		u.funcs[declared.Name.Name] = append(u.funcs[declared.Name.Name], declared)
		return false
	case *ast.TypeSpec:
		u.types[declared.Name.Name] = declared.Type
	}

	return true
}

// follow visits the body of every function and method of the file with the
// given name that was not visited yet.
func (u *exampleUse) follow(name string) {
	for _, decl := range u.funcs[name] {
		u.enter(decl)
	}
}

// enter visits the body of decl once.
func (u *exampleUse) enter(decl *ast.FuncDecl) {
	if u.visited[decl] || decl.Body == nil {
		return
	}
	u.visited[decl] = true

	if u.isTypedRecorder(decl) {
		u.typedRecorders++
	}

	ast.Inspect(decl.Body, u.visit)
}

// visit counts a call or a type assertion, and follows a call into the
// file. A type switch holds a type assertion, so it is counted as one.
func (u *exampleUse) visit(node ast.Node) bool {
	switch visited := node.(type) {
	case *ast.TypeAssertExpr:
		u.assertions++
	case *ast.CallExpr:
		name := calledName(visited.Fun)
		u.calls[name]++
		u.follow(name)
	}

	return true
}

// isTypedRecorder reports whether decl is a method that returns
// (ddd.Event[E], error) with a return of the result of Record, on a struct
// that embeds ddd.Aggregate[E], E being a sealed interface of payloads.
func (u *exampleUse) isTypedRecorder(decl *ast.FuncDecl) bool {
	events, ok := eventTypeReturned(decl)

	return ok &&
		returnsRecord(decl.Body) &&
		embeds(u.types[receiverName(decl)], "ddd.Aggregate["+events+"]") &&
		isSealedEventInterface(u.types[events])
}

// eventTypeReturned returns E when the results of decl are
// (ddd.Event[E], error).
func eventTypeReturned(decl *ast.FuncDecl) (string, bool) {
	results := decl.Type.Results
	if results == nil || len(results.List) != 2 || types.ExprString(results.List[1].Type) != "error" {
		return "", false
	}

	inner, ok := strings.CutPrefix(types.ExprString(results.List[0].Type), "ddd.Event[")
	if !ok {
		return "", false
	}

	return strings.CutSuffix(inner, "]")
}

// returnsRecord reports whether body holds a return statement whose only
// result is a call to Record.
func returnsRecord(body *ast.BlockStmt) bool {
	found := false

	ast.Inspect(body, func(node ast.Node) bool {
		if statement, ok := node.(*ast.ReturnStmt); ok && len(statement.Results) == 1 {
			found = found || isCallTo(statement.Results[0], "Record")
		}

		return true
	})

	return found
}

// isCallTo reports whether expr is a call made by the given name.
func isCallTo(expr ast.Expr, name string) bool {
	call, ok := expr.(*ast.CallExpr)

	return ok && calledName(call.Fun) == name
}

// receiverName returns the name of the type decl is a method of, without
// the pointer, or the empty string when decl is a function.
func receiverName(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) != 1 {
		return ""
	}

	return strings.TrimPrefix(types.ExprString(decl.Recv.List[0].Type), "*")
}

// embeds reports whether declared is a struct or an interface that embeds
// the type written as embedded.
func embeds(declared ast.Expr, embedded string) bool {
	return slices.ContainsFunc(fieldsOf(declared), func(field *ast.Field) bool {
		return len(field.Names) == 0 && types.ExprString(field.Type) == embedded
	})
}

// isSealedEventInterface reports whether declared is an interface that
// embeds ddd.EventNamer and has an unexported method, which no type of
// another package can implement.
func isSealedEventInterface(declared ast.Expr) bool {
	if _, ok := declared.(*ast.InterfaceType); !ok {
		return false
	}

	return embeds(declared, "ddd.EventNamer") && slices.ContainsFunc(fieldsOf(declared), isUnexportedMethod)
}

// isUnexportedMethod reports whether field is a method of an interface
// with an unexported name.
func isUnexportedMethod(field *ast.Field) bool {
	return len(field.Names) == 1 && !field.Names[0].IsExported()
}

// fieldsOf returns the fields of a struct or the methods and embedded types
// of an interface, and nothing for anything else.
func fieldsOf(declared ast.Expr) []*ast.Field {
	switch declared := declared.(type) {
	case *ast.StructType:
		return declared.Fields.List
	case *ast.InterfaceType:
		return declared.Methods.List
	default:
		return nil
	}
}

// oneEventOneFact is the phrase the documentation of ddd uses for the rule
// that one event never represents two facts relevant to the business.
const oneEventOneFact = "one event never represents two facts relevant to the business"

// declarationDocs returns the doc comment of every function and of every
// variable declared at the top level of the non-test Go files of dir, by
// name, with its words separated by single spaces.
func declarationDocs(t *testing.T, dir string) map[string]string {
	t.Helper()

	docs := map[string]string{}
	for _, file := range goFilesIn(t, dir, false) {
		ast.Inspect(parseGoFile(t, file), func(node ast.Node) bool {
			recordDoc(docs, node)

			return true
		})
	}

	return docs
}

// recordDoc adds to docs the doc comment of node when node declares a
// function or a variable.
func recordDoc(docs map[string]string, node ast.Node) {
	switch declared := node.(type) {
	case *ast.FuncDecl:
		docs[declared.Name.Name] = flatDoc(declared.Doc)
	case *ast.ValueSpec:
		for _, name := range declared.Names {
			docs[name.Name] = flatDoc(declared.Doc)
		}
	}
}

// flatDoc returns the text of comment with its words separated by single
// spaces, so that a phrase wrapped across lines is still found.
func flatDoc(comment *ast.CommentGroup) string {
	return strings.Join(strings.Fields(comment.Text()), " ")
}

func TestRepositoryRules(t *testing.T) {
	t.Run("MARSH-18 the non-test code of the core imports only the standard library", func(t *testing.T) {
		module := readGoMod(t).module
		fset := token.NewFileSet()
		inspected := 0

		err := filepath.WalkDir(".", func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if entry.IsDir() {
				switch {
				case file == ".":
					return nil
				case entry.Name() == ".git", entry.Name() == ".specs", isModuleRoot(file):
					return filepath.SkipDir
				}

				return nil
			}

			if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
				return nil
			}

			parsed, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			inspected++

			for _, spec := range parsed.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}

				if imported == module {
					continue
				}
				if rel, ok := strings.CutPrefix(imported, module+"/"); ok {
					if inNestedModule(path.Clean(rel)) {
						t.Errorf("%s imports %q, which is another module of the repository", file, imported)
					}
					continue
				}

				first, _, _ := strings.Cut(imported, "/")
				if strings.Contains(first, ".") {
					t.Errorf("%s imports %q, which is outside the standard library", file, imported)
				}
			}

			return nil
		})
		if err != nil {
			t.Fatalf("walking the core: %v", err)
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the walk of the core is broken")
		}
	})

	t.Run("PROTO-05 the go.mod of the core requires no module other than go-cmp", func(t *testing.T) {
		for _, required := range readGoMod(t).requires {
			if required != allowedRequirement {
				t.Errorf("go.mod requires %s; the core may require only %s", required, allowedRequirement)
			}
		}
	})

	t.Run("DDD-41 the non-test code of ddd and dddtest imports only the standard library and this module", func(t *testing.T) {
		module := readGoMod(t).module
		inspected := 0

		for _, dir := range dddDirs() {
			if isModuleRoot(dir) {
				t.Errorf("%s holds a go.mod: a nested module would hide the package from the rules of the core", dir)
			}

			for _, file := range goFilesIn(t, dir, false) {
				inspected++

				for _, imported := range importsOf(t, file) {
					if !inStandardLibrary(imported) && !inModule(imported, module) {
						t.Errorf("%s imports %q, which is neither in the standard library nor in this module", file, imported)
					}
				}
			}
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the reading of ddd and dddtest is broken")
		}
	})

	t.Run("DDD-42 ddd and dddtest import no other capability package of the foundation", func(t *testing.T) {
		module := readGoMod(t).module
		allowed := []string{module + "/ddd", module + "/ddd/dddtest"}
		inspected := 0
		ofThisRepository := 0

		for _, dir := range dddDirs() {
			for _, file := range goFilesIn(t, dir, true) {
				inspected++

				for _, imported := range importsOf(t, file) {
					if imported != module && !strings.HasPrefix(imported, module+"/") {
						continue
					}
					ofThisRepository++

					if !slices.Contains(allowed, imported) {
						t.Errorf("%s imports %q; ddd and dddtest may import only %s of this repository", file, imported, strings.Join(allowed, " and "))
					}
				}
			}
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the reading of ddd and dddtest is broken")
		}
		if ofThisRepository == 0 {
			t.Fatalf("found no import of %s in %d files, though the tests of ddd import it: the matching of import paths is broken", allowed[0], inspected)
		}
	})

	t.Run("DDD-43 ddd carries a doc.go, an example_test.go and a docs directory with Markdown", func(t *testing.T) {
		for _, file := range []string{"ddd/doc.go", "ddd/example_test.go"} {
			info, err := os.Stat(file)
			if err != nil {
				t.Errorf("%s is missing: %v", file, err)
				continue
			}
			if !info.Mode().IsRegular() {
				t.Errorf("%s is not a regular file", file)
			}
		}

		entries, err := os.ReadDir("ddd/docs")
		if err != nil {
			t.Fatalf("ddd/docs is not a readable directory: %v", err)
		}

		documents := 0
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
				documents++
			}
		}
		if documents == 0 {
			t.Errorf("ddd/docs holds no .md file among its %d entries", len(entries))
		}
	})

	t.Run("DDD-57 ddd carries the example ExampleOn, in which a domain method returns the event Record returned, the event is published and a handler subscribed with On receives it typed", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		if len(useOf(file, "ExampleOn").visited) == 0 {
			t.Fatalf("%s declares no function ExampleOn", dddExamples)
		}
		if !hasOutput(file, "On") {
			t.Errorf("ExampleOn has no output comment, so go test does not run it")
		}

		use := useOf(file, "ExampleOn")

		for _, wanted := range []string{"ddd.On", "Record", "Publish"} {
			if use.calls[wanted] == 0 {
				t.Errorf("ExampleOn and the declarations of %s it calls never call %s", dddExamples, wanted)
			}
		}
		for _, refused := range []string{"UncommittedEvents", "CommitEvents"} {
			if use.calls[refused] != 0 {
				t.Errorf("ExampleOn and the declarations of %s it calls call %s %d times, want none", dddExamples, refused, use.calls[refused])
			}
		}
		if use.assertions != 0 {
			t.Errorf("ExampleOn and the declarations of %s it calls hold %d type assertions or type switches, want none", dddExamples, use.assertions)
		}
		if use.typedRecorders == 0 {
			t.Errorf("ExampleOn calls no method that returns the result of Record as a ddd.Event[E] on a struct embedding ddd.Aggregate[E], E being an interface that embeds ddd.EventNamer and has an unexported method")
		}
	})

	t.Run("DDD-71 ddd carries the runnable examples of the state changes, an accepted command, a rejected one, a negative outcome, the saving side and the two specifications", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		wanted := []string{
			"ExampleAggregate_CommitEvents",
			"ExampleAggregate_Record",
			"ExampleAggregate_Record_negativeOutcome",
			"ExampleAggregate_Record_rejected",
			"ExampleNewFirstFailureSpecification",
			"ExampleSpecification_Unless",
			"ExampleStateChanges",
		}

		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Errorf("runnable examples of %s mismatch (-want +got):\n%s", dddExamples, diff)
		}
	})

	t.Run("DDD-81 ddd carries a runnable example that restores stored events and applies them", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		wanted := []string{"ExampleRestoreEvent"}
		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Errorf("runnable examples of %s mismatch (-want +got):\n%s", dddExamples, diff)
		}

		lines := strings.Split(strings.TrimSpace(exampleOutput(file, "RestoreEvent")), "\n")
		if diff := cmp.Diff("0", lines[len(lines)-1]); diff != "" {
			t.Errorf("the last output line of ExampleRestoreEvent is not the count of uncommitted events, 0 (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-74 the documentation of NewStateChanges and of ErrAmbiguousStateChange states that one event never represents two facts relevant to the business, so each payload type has one state change", func(t *testing.T) {
		docs := declarationDocs(t, "ddd")

		for _, name := range []string{"NewStateChanges", "ErrAmbiguousStateChange"} {
			documentation, declared := docs[name]
			if !declared {
				t.Errorf("ddd declares no %s", name)
				continue
			}
			for _, phrase := range []string{oneEventOneFact, "each payload type has exactly one state change in the table"} {
				if !strings.Contains(strings.ToLower(documentation), phrase) {
					t.Errorf("the doc comment of ddd.%s does not state %q:\n%s", name, phrase, documentation)
				}
			}
		}
	})

	t.Run("no Go file suppresses a lint finding", func(t *testing.T) {
		inspected := 0

		err := filepath.WalkDir(".", func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if entry.IsDir() {
				if entry.Name() == ".git" || entry.Name() == ".specs" {
					return filepath.SkipDir
				}

				return nil
			}

			if !strings.HasSuffix(file, ".go") {
				return nil
			}
			inspected++

			for _, found := range suppressionsIn(t, file) {
				t.Errorf("%s:%d: holds the suppression directive %q; a lint finding is fixed in the code", file, found.line, found.directive)
			}

			return nil
		})
		if err != nil {
			t.Fatalf("walking the repository: %v", err)
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the walk of the repository is broken")
		}
	})
}
