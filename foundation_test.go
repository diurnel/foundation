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

// dddExamples and esExamples are the files that hold the examples of ddd
// and of es, relative to the root of the core.
const (
	dddExamples = "ddd/example_test.go"
	esExamples  = "es/example_test.go"
)

// normalizedText returns text with every run of white space, line breaks
// included, turned into one space, so that a phrase wrapped over several
// lines of a comment or a page is found.
func normalizedText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// declarationDoc returns the doc comment of the type, function or method
// of file named name, a method written as Type.Method, or "" when the file
// declares none.
func declarationDoc(t *testing.T, file, name string) string {
	t.Helper()

	for _, declaration := range parseGoFile(t, file).Decls {
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			if declaredName(declared) == name {
				return declared.Doc.Text()
			}
		case *ast.GenDecl:
			if typeDeclares(declared, name) {
				return declared.Doc.Text()
			}
		}
	}

	return ""
}

// declaredName returns the name of a function, or Type.Method for a
// method, without the type parameters of the receiver.
func declaredName(function *ast.FuncDecl) string {
	if function.Recv == nil {
		return function.Name.Name
	}

	receiver, _, _ := strings.Cut(receiverName(function), "[")

	return receiver + "." + function.Name.Name
}

// typeDeclares reports whether declaration declares the type name.
func typeDeclares(declaration *ast.GenDecl, name string) bool {
	return slices.ContainsFunc(declaration.Specs, func(spec ast.Spec) bool {
		typeSpec, ok := spec.(*ast.TypeSpec)

		return ok && typeSpec.Name.Name == name
	})
}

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
// the package ddd, likewise for es and estest, and the bare name for any
// other function or method, such as "record" for aggregate.record.
// Explicit type arguments are kept as "[...]", so that ddd.On[E, P] is not
// taken for ddd.On.
func calledName(fun ast.Expr) string {
	switch called := fun.(type) {
	case *ast.Ident:
		return called.Name
	case *ast.SelectorExpr:
		return foundationQualifier(called.X) + called.Sel.Name
	case *ast.IndexExpr:
		return calledName(called.X) + "[...]"
	case *ast.IndexListExpr:
		return calledName(called.X) + "[...]"
	default:
		return ""
	}
}

// foundationPackages are the names of the packages of the foundation that
// the examples import.
var foundationPackages = []string{"ddd", "es", "estest"}

// foundationQualifier returns "ddd." when x is the identifier ddd, likewise
// for the other foundationPackages, and the empty string otherwise.
func foundationQualifier(x ast.Expr) string {
	if ident, ok := x.(*ast.Ident); ok && slices.Contains(foundationPackages, ident.Name) {
		return ident.Name + "."
	}

	return ""
}

// exampleUse is what an example does, in its own body and in the functions
// and methods of its file that it calls, directly or not.
type exampleUse struct {
	funcs      map[string][]*ast.FuncDecl
	visited    map[*ast.FuncDecl]bool
	calls      map[string]int
	assertions int
}

// useOf returns what the function named name does in file. It visits
// nothing when the file declares no such function.
func useOf(file *ast.File, name string) *exampleUse {
	use := &exampleUse{
		funcs:   map[string][]*ast.FuncDecl{},
		visited: map[*ast.FuncDecl]bool{},
		calls:   map[string]int{},
	}

	for _, decl := range file.Decls {
		if function, ok := decl.(*ast.FuncDecl); ok {
			use.funcs[function.Name.Name] = append(use.funcs[function.Name.Name], function)
		}
	}
	use.follow(name)

	return use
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

// references reports whether the example, or a declaration it calls,
// names the identifier name of the package pkg.
func (u *exampleUse) references(pkg, name string) bool {
	for decl := range u.visited {
		found := false
		ast.Inspect(decl.Body, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			found = found || (ok && foundationQualifier(selector.X) == pkg+"." && selector.Sel.Name == name)

			return !found
		})
		if found {
			return true
		}
	}

	return false
}

// commandHandlers returns the functions of file whose body, function
// literals included, calls the methods Load, Save and Publish.
func commandHandlers(file *ast.File) []*ast.FuncDecl {
	var found []*ast.FuncDecl
	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if ok && function.Body != nil && callsMethod(function.Body, "Load") && callsMethod(function.Body, "Save") && callsMethod(function.Body, "Publish") {
			found = append(found, function)
		}
	}

	return found
}

// domainMethodsCalled returns, sorted and once each, the methods of
// domain that body calls itself.
func domainMethodsCalled(body *ast.BlockStmt, domain []string) []string {
	var called []string
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && slices.Contains(domain, selector.Sel.Name) {
			called = append(called, selector.Sel.Name)
		}

		return true
	})
	slices.Sort(called)

	return slices.Compact(called)
}

// methodCall returns the call of a method named method that expr is, or
// nil.
func methodCall(expr ast.Expr, method string) *ast.CallExpr {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return nil
	}
	if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && selector.Sel.Name == method {
		return call
	}

	return nil
}

// boundTo returns the name of the identifier that the first assignment of
// body from a call of the method named method binds to its result at
// index, or "" when there is none.
func boundTo(body *ast.BlockStmt, method string, index int) string {
	name := ""
	ast.Inspect(body, func(node ast.Node) bool {
		assign, ok := node.(*ast.AssignStmt)
		if !ok || name != "" || len(assign.Rhs) != 1 || methodCall(assign.Rhs[0], method) == nil || index >= len(assign.Lhs) {
			return name == ""
		}
		if ident, isIdent := assign.Lhs[index].(*ast.Ident); isIdent {
			name = ident.Name
		}

		return false
	})

	return name
}

// argumentOf returns the name of the identifier that the first call in
// body of the method named method passes at index, or "" when it passes
// no identifier there.
func argumentOf(body *ast.BlockStmt, method string, index int) string {
	name, seen := "", false
	ast.Inspect(body, func(node ast.Node) bool {
		expr, ok := node.(ast.Expr)
		call := (*ast.CallExpr)(nil)
		if ok {
			call = methodCall(expr, method)
		}
		if seen || call == nil {
			return !seen
		}
		seen = true
		if index < len(call.Args) {
			if ident, isIdent := call.Args[index].(*ast.Ident); isIdent {
				name = ident.Name
			}
		}

		return false
	})

	return name
}

// callsAny reports whether the example called one of names.
func (u *exampleUse) callsAny(names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return u.calls[name] > 0 })
}

// exampleAggregate is the aggregate the examples of a file use, found by
// its sealed event interface: an interface of the file with an unexported
// method whose one parameter is a pointer to a struct of the file.
type exampleAggregate struct {
	file *ast.File
	// name is the name of the struct of the aggregate.
	name string
	// fields is the struct of the aggregate.
	fields *ast.StructType
	// events is the name of the sealed event interface.
	events string
	// seal is the name of the unexported method of events.
	seal string
}

// aggregatesOf returns, sorted by name, every aggregate the file declares:
// one for each sealed event interface of a struct of its own.
func aggregatesOf(file *ast.File) []exampleAggregate {
	structs := map[string]*ast.StructType{}
	interfaces := map[string]*ast.InterfaceType{}
	ast.Inspect(file, func(node ast.Node) bool {
		if spec, ok := node.(*ast.TypeSpec); ok {
			switch declared := spec.Type.(type) {
			case *ast.StructType:
				structs[spec.Name.Name] = declared
			case *ast.InterfaceType:
				interfaces[spec.Name.Name] = declared
			}
		}

		return true
	})

	var found []exampleAggregate
	for events, declared := range interfaces {
		for _, method := range declared.Methods.List {
			name, param, ok := unexportedMethodOfOnePointer(method)
			if fields, isStruct := structs[param]; ok && isStruct {
				found = append(found, exampleAggregate{file: file, name: param, fields: fields, events: events, seal: name})
			}
		}
	}
	slices.SortFunc(found, func(a, b exampleAggregate) int { return strings.Compare(a.events+"."+a.name, b.events+"."+b.name) })

	return found
}

// unexportedMethodOfOnePointer returns the name of the interface method
// and the name of the type its one parameter points to, when the method is
// unexported and takes a pointer to a named type.
func unexportedMethodOfOnePointer(method *ast.Field) (name, pointed string, ok bool) {
	signature, isFunc := method.Type.(*ast.FuncType)
	if !isFunc || len(method.Names) != 1 || method.Names[0].IsExported() || len(signature.Params.List) != 1 {
		return "", "", false
	}

	star, isStar := signature.Params.List[0].Type.(*ast.StarExpr)
	if !isStar {
		return "", "", false
	}
	ident, isIdent := star.X.(*ast.Ident)
	if !isIdent {
		return "", "", false
	}

	return method.Names[0].Name, ident.Name, true
}

// usesFoundation reports whether node names an identifier of one of the
// foundationPackages.
func usesFoundation(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if selector, ok := n.(*ast.SelectorExpr); ok && foundationQualifier(selector.X) != "" {
			found = true
		}

		return !found
	})

	return found
}

// methods returns the methods of the file declared on the type name,
// through a pointer or not.
func (a exampleAggregate) methods(name string) []*ast.FuncDecl {
	var found []*ast.FuncDecl
	for _, decl := range a.file.Decls {
		if function, ok := decl.(*ast.FuncDecl); ok && receiverName(function) == name {
			found = append(found, function)
		}
	}

	return found
}

// domainMethods returns the names of the methods of the aggregate that
// return (events, error).
func (a exampleAggregate) domainMethods() []string {
	decls := a.domainMethodDecls()
	names := make([]string, 0, len(decls))
	for _, method := range decls {
		names = append(names, method.Name.Name)
	}

	return names
}

// domainMethodDecls returns the methods of the aggregate that return
// (events, error).
func (a exampleAggregate) domainMethodDecls() []*ast.FuncDecl {
	var found []*ast.FuncDecl
	for _, method := range a.methods(a.name) {
		results := method.Type.Results
		if results != nil && len(results.List) == 2 &&
			types.ExprString(results.List[0].Type) == a.events &&
			types.ExprString(results.List[1].Type) == "error" {
			found = append(found, method)
		}
	}

	return found
}

// factMethods returns the EventName and the seal method of every fact of
// the aggregate: every type of the file, other than the aggregate, that
// implements the seal method.
func (a exampleAggregate) factMethods() []*ast.FuncDecl {
	var found []*ast.FuncDecl
	for _, decl := range a.file.Decls {
		method, ok := decl.(*ast.FuncDecl)
		if ok && method.Recv != nil && method.Name.Name == a.seal && receiverName(method) != a.name {
			found = append(found, a.methods(receiverName(method))...)
		}
	}

	return slices.DeleteFunc(found, func(method *ast.FuncDecl) bool {
		return method.Name.Name != a.seal && method.Name.Name != "EventName"
	})
}

// recorders returns the names of the methods of the aggregate that call
// the seal method of a fact.
func (a exampleAggregate) recorders() []string {
	var names []string
	for _, method := range a.methods(a.name) {
		if method.Name.Name != a.seal && callsMethod(method.Body, a.seal) {
			names = append(names, method.Name.Name)
		}
	}

	return names
}

// callsMethod reports whether body calls a method of the given name.
func callsMethod(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && selector.Sel.Name == name {
				found = true
			}
		}

		return !found
	})

	return found
}

// appliesBeforeReturning reports the domain methods of the aggregate that
// return a fact other than through a method that applies it first.
func (a exampleAggregate) appliesBeforeReturning() []string {
	recorders := a.recorders()

	var offenders []string
	for _, name := range a.domainMethods() {
		for _, method := range a.methods(a.name) {
			if method.Name.Name == name && !returnsOnlyThrough(method.Body, recorders) {
				offenders = append(offenders, name)
			}
		}
	}

	return offenders
}

// returnsOnlyThrough reports whether every return statement of body whose
// fact is not nil returns a call to one of recorders.
func returnsOnlyThrough(body *ast.BlockStmt, recorders []string) bool {
	through := true
	ast.Inspect(body, func(node ast.Node) bool {
		statement, ok := node.(*ast.ReturnStmt)
		if !ok || len(statement.Results) != 2 {
			return true
		}
		if ident, isIdent := statement.Results[0].(*ast.Ident); isIdent && ident.Name == "nil" {
			return true
		}

		call, isCall := statement.Results[0].(*ast.CallExpr)
		through = through && isCall && slices.Contains(recorders, calledName(call.Fun))

		return true
	})

	return through
}

// sealsOnlyDelegate returns the number of implementations of the seal
// method in the file, and the receivers of those whose body does anything
// but call one unexported method of the aggregate given as parameter.
func (a exampleAggregate) sealsOnlyDelegate() (int, []string) {
	implementations := 0
	var offenders []string

	for _, decl := range a.file.Decls {
		method, ok := decl.(*ast.FuncDecl)
		if !ok || method.Recv == nil || method.Name.Name != a.seal || receiverName(method) == a.name {
			continue
		}
		implementations++

		if !delegatesToUnexportedMethod(method) {
			offenders = append(offenders, receiverName(method))
		}
	}

	return implementations, offenders
}

// delegatesToUnexportedMethod reports whether the body of method is one
// call of an unexported method on its one parameter.
func delegatesToUnexportedMethod(method *ast.FuncDecl) bool {
	params := method.Type.Params.List
	if len(params) != 1 || len(params[0].Names) != 1 || len(method.Body.List) != 1 {
		return false
	}

	statement, ok := method.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := statement.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	receiver, ok := selector.X.(*ast.Ident)

	return ok && receiver.Name == params[0].Names[0].Name && !selector.Sel.IsExported()
}

// receiverName returns the name of the type decl is a method of, without
// the pointer, or the empty string when decl is a function.
func receiverName(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) != 1 {
		return ""
	}

	return strings.TrimPrefix(types.ExprString(decl.Recv.List[0].Type), "*")
}

// checkExampleAggregate reports every way in which the aggregate of the
// examples of file falls short of an aggregate that imports nothing of
// the foundation: a field, a domain method, or the EventName or seal
// method of a fact, that names an identifier of the foundation; no domain
// method; a domain method that returns its fact unapplied; a fact whose
// seal does more than call one unexported method of the aggregate. It
// returns the aggregate. path is where file was read from.
func checkExampleAggregate(t *testing.T, path string, file *ast.File) exampleAggregate {
	t.Helper()

	found := aggregatesOf(file)
	if len(found) == 0 {
		t.Fatalf("%s declares no sealed event interface: an interface with an unexported method whose one parameter is a pointer to a struct of the file", path)
	}
	if len(found) > 1 {
		names := make([]string, 0, len(found))
		for _, candidate := range found {
			names = append(names, candidate.events+" of "+candidate.name)
		}
		t.Fatalf("%s declares %d sealed event interfaces (%s), want one: the examples share one aggregate", path, len(found), strings.Join(names, ", "))
	}
	aggregate := found[0]

	if usesFoundation(aggregate.fields) {
		t.Errorf("the aggregate %s of %s has a field of a type of the foundation", aggregate.name, path)
	}
	for _, method := range aggregate.domainMethodDecls() {
		if usesFoundation(method.Body) {
			t.Errorf("the domain method %s of %s in %s names an identifier of the foundation", method.Name.Name, aggregate.name, path)
		}
	}
	for _, method := range aggregate.factMethods() {
		if usesFoundation(method) {
			t.Errorf("the method %s of the fact %s in %s names an identifier of the foundation", method.Name.Name, receiverName(method), path)
		}
	}
	if len(aggregate.domainMethods()) == 0 {
		t.Errorf("the aggregate %s of %s has no domain method returning (%s, error)", aggregate.name, path, aggregate.events)
	}
	if offenders := aggregate.appliesBeforeReturning(); len(offenders) != 0 {
		t.Errorf("the domain methods %v of %s return a fact without applying it through a method that calls %s", offenders, aggregate.name, aggregate.seal)
	}

	implementations, offenders := aggregate.sealsOnlyDelegate()
	if implementations == 0 {
		t.Errorf("no fact of %s implements %s", aggregate.events, aggregate.seal)
	}
	if len(offenders) != 0 {
		t.Errorf("the %s of %v does more than call one unexported method of %s", aggregate.seal, offenders, aggregate.name)
	}

	return aggregate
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

	t.Run("ES-22 the non-test code of es imports only the standard library and ddd, and of estest only the standard library, ddd and es", func(t *testing.T) {
		importPath := readGoMod(t).module
		allowed := map[string][]string{
			"es":        {importPath + "/ddd"},
			"es/estest": {importPath + "/ddd", importPath + "/es"},
		}
		inspected := 0
		ofThisRepository := 0

		for _, dir := range []string{"es", "es/estest"} {
			if isModuleRoot(dir) {
				t.Errorf("%s holds a go.mod: a nested module would hide the package from the rules of the core", dir)
			}

			for _, file := range goFilesIn(t, dir, false) {
				inspected++

				for _, imported := range importsOf(t, file) {
					if inStandardLibrary(imported) {
						continue
					}
					if strings.HasPrefix(imported, importPath+"/") {
						ofThisRepository++
					}

					if !slices.Contains(allowed[dir], imported) {
						t.Errorf("%s imports %q; %s may import only the standard library and %s", file, imported, dir, strings.Join(allowed[dir], " and "))
					}
				}
			}
		}

		if inspected == 0 {
			t.Fatalf("inspected no file: the reading of es and estest is broken")
		}
		if ofThisRepository == 0 {
			t.Fatalf("found no import of this module in %d files, though es imports ddd: the matching of import paths is broken", inspected)
		}
	})

	t.Run("DDD-57 ddd carries the example ExampleOn, in which a domain method of an aggregate with no field of ddd returns its fact, the fact is wrapped by NewAggregateEvent and published, and a handler subscribed with On receives it typed", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		wanted := []string{"ExampleOn"}
		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Fatalf("runnable examples of %s mismatch (-want +got):\n%s", dddExamples, diff)
		}

		aggregate := checkExampleAggregate(t, dddExamples, file)
		use := useOf(file, "ExampleOn")

		for _, called := range []string{"ddd.NewAggregateEvent", "ddd.On", "Publish"} {
			if use.calls[called] == 0 {
				t.Errorf("ExampleOn and the declarations of %s it calls never call %s", dddExamples, called)
			}
		}
		if !use.callsAny(aggregate.domainMethods()) {
			t.Errorf("ExampleOn calls none of the domain methods %v of %s", aggregate.domainMethods(), aggregate.name)
		}
		if use.assertions != 0 {
			t.Errorf("ExampleOn and the declarations of %s it calls hold %d type assertions or type switches, want none", dddExamples, use.assertions)
		}
	})

	t.Run("DDD-88 ddd carries the runnable examples of an accepted command, a rejected one and a negative outcome, on an aggregate with no field of ddd whose sealed facts only call an unexported method of it", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		wanted := []string{
			"ExampleNewAggregateEvent",
			"ExampleNewAggregateEvent_negativeOutcome",
			"ExampleNewAggregateEvent_rejected",
		}
		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Errorf("runnable examples of %s mismatch (-want +got):\n%s", dddExamples, diff)
		}

		aggregate := checkExampleAggregate(t, dddExamples, file)

		for _, example := range wanted {
			if !useOf(file, example).callsAny(aggregate.domainMethods()) {
				t.Errorf("%s calls none of the domain methods %v of %s", example, aggregate.domainMethods(), aggregate.name)
			}
		}
		for _, example := range []string{"ExampleNewAggregateEvent", "ExampleNewAggregateEvent_negativeOutcome"} {
			if useOf(file, example).calls["ddd.NewAggregateEvent"] == 0 {
				t.Errorf("%s does not wrap the fact with ddd.NewAggregateEvent", example)
			}
		}
	})

	t.Run("DDD-71 ddd carries the runnable examples of the two specifications", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		wanted := []string{
			"ExampleNewFirstFailureSpecification",
			"ExampleSpecification_Unless",
		}

		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Errorf("runnable examples of %s mismatch (-want +got):\n%s", dddExamples, diff)
		}
	})

	t.Run("DDD-81 ddd carries a runnable example that restores stored events and gives their payloads to the Evolve of an aggregate with no field of ddd", func(t *testing.T) {
		file := parseGoFile(t, dddExamples)

		wanted := []string{"ExampleRestoreEvent"}
		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Errorf("runnable examples of %s mismatch (-want +got):\n%s", dddExamples, diff)
		}

		aggregate := checkExampleAggregate(t, dddExamples, file)
		use := useOf(file, "ExampleRestoreEvent")

		for _, called := range []string{"ddd.RestoreEvent", "Evolve"} {
			if use.calls[called] == 0 {
				t.Errorf("ExampleRestoreEvent and the declarations of %s it calls never call %s", dddExamples, called)
			}
		}
		if !slices.Contains(aggregate.recorders(), "record") {
			t.Errorf("the methods of %s that apply a fact, %v, lack its local record: the reading of the aggregate is broken", aggregate.name, aggregate.recorders())
		}
		for _, name := range []string{"ddd.NewEvent", "ddd.NewAggregateEvent", "record"} {
			if use.calls[name] != 0 {
				t.Errorf("ExampleRestoreEvent calls %s %d times, want none: a restored fact is applied through Evolve, neither created nor recorded again", name, use.calls[name])
			}
		}
	})

	t.Run("ES-24 the documentation and the runnable examples of es state the command handler: exactly one command method, its one fact saved with the revision Load returned, ErrConflict on a second Save, and estest.NewRepository in the tests", func(t *testing.T) {
		file := parseGoFile(t, esExamples)

		wanted := []string{"Example", "ExampleNewSnapshotter", "ExampleStreamReader_Read"}
		if diff := cmp.Diff(wanted, runnableExamples(t, file, wanted)); diff != "" {
			t.Errorf("runnable examples of %s mismatch (-want +got):\n%s", esExamples, diff)
		}

		aggregate := checkExampleAggregate(t, esExamples, file)
		use := useOf(file, "Example")
		for _, called := range []string{"estest.NewEventStore", "Load", "Save", "Publish"} {
			if use.calls[called] == 0 {
				t.Errorf("Example and the declarations of %s it calls never call %s", esExamples, called)
			}
		}
		if !use.references("es", "ErrConflict") {
			t.Errorf("Example and the declarations of %s it calls never name es.ErrConflict: the conflict of a second Save is not shown", esExamples)
		}

		handlers := commandHandlers(file)
		if len(handlers) == 0 {
			t.Errorf("%s declares no command handler: a function whose body calls Load, Save and Publish", esExamples)
		}
		for _, handler := range handlers {
			name := handler.Name.Name
			if !use.visited[handler] {
				t.Errorf("Example never reaches the command handler %s", name)
			}
			if called := domainMethodsCalled(handler.Body, aggregate.domainMethods()); len(called) != 1 {
				t.Errorf("the command handler %s calls the domain methods %v, want exactly one", name, called)
			}
			if revision := boundTo(handler.Body, "Load", 1); revision == "" || argumentOf(handler.Body, "Save", 1) != revision {
				t.Errorf("the command handler %s does not save with the revision its Load returned (%q)", name, revision)
			}
			if event := boundTo(handler.Body, "Save", 0); event == "" || argumentOf(handler.Body, "Publish", 1) != event {
				t.Errorf("the command handler %s does not publish the event its Save returned (%q)", name, event)
			}
		}

		texts := map[string]string{
			"es/doc.go":     packageDoc(t, "es/doc.go"),
			"es/docs/es.md": readText(t, "es/docs/es.md"),
		}
		for source, text := range texts {
			for _, phrase := range []string{"exactly one command method", "the revision Load returned", "ErrConflict", "estest.NewRepository", "not saved"} {
				if !strings.Contains(normalizedText(strings.ReplaceAll(text, "`", "")), phrase) {
					t.Errorf("%s does not say %q", source, phrase)
				}
			}
		}
	})

	t.Run("ES-25 the doc comments of Revision and Load state the valid revision at version 0 of an empty stream, that a handler which creates an aggregate calls Load too, and that Load never returns the zero Revision without an error", func(t *testing.T) {
		docs := map[string]string{
			"Revision":        declarationDoc(t, "es/revision.go", "Revision"),
			"Repository.Load": declarationDoc(t, "es/aggregaterepository.go", "Repository.Load"),
		}
		phrases := map[string][]string{
			"Revision":        {"empty stream returns the aggregate as create builds it with a valid Revision at version 0", "a handler that creates an aggregate calls Load too", "The zero Revision", "Load never returns without an error"},
			"Repository.Load": {"An empty stream returns the aggregate as create builds it, with a valid Revision at version 0", "a handler that creates an aggregate calls Load too", "Load never returns the zero Revision without an error"},
		}
		for name, doc := range docs {
			if doc == "" {
				t.Errorf("found no doc comment of %s: the reading of es is broken", name)
			}
			for _, phrase := range phrases[name] {
				if !strings.Contains(normalizedText(doc), phrase) {
					t.Errorf("the doc comment of %s does not say %q", name, phrase)
				}
			}
		}
	})

	t.Run("ES-49 the documentation of the snapshots says a snapshot is a last-resort cache and that a stream bounded by the business, such as closing the books of a period, comes first", func(t *testing.T) {
		texts := map[string]string{
			"es/doc.go":     packageDoc(t, "es/doc.go"),
			"es/docs/es.md": readText(t, "es/docs/es.md"),
		}
		for source, text := range texts {
			for _, phrase := range []string{"a snapshot is a last-resort cache", "a stream bounded by the business comes first"} {
				if !strings.Contains(strings.ToLower(normalizedText(text)), phrase) {
					t.Errorf("%s does not say %q", source, phrase)
				}
			}
		}
		if !strings.Contains(readText(t, "es/docs/es.md"), "closing the books") {
			t.Errorf("es/docs/es.md does not give closing the books of a period as the stream bounded by the business")
		}
	})

	t.Run("ES-28 ddd/docs/ddd.md shows the command handler with Load returning an es.Revision and Save taking it, and names es.StreamVersionKey as where es puts the stream version of each event it restores", func(t *testing.T) {
		text := normalizedText(readText(t, "ddd/docs/ddd.md"))
		for _, phrase := range []string{
			"order, revision, err := orders.Load(ctx, command.OrderID)",
			"orders.Save(ctx, revision, placed)",
			"es.Revision[OrderEvent]",
			"the repository of `es` puts it in the metadata of each event it restores, and of each event it saves, under `es.StreamVersionKey`",
		} {
			if !strings.Contains(text, phrase) {
				t.Errorf("ddd/docs/ddd.md does not say %q", phrase)
			}
		}
		if !strings.Contains(packageDoc(t, "ddd/doc.go"), "orders.Save(ctx, revision, placed)") {
			t.Errorf("the command handler of ddd/doc.go does not pass the revision to Save")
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
