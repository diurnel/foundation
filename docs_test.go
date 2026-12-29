package foundation_test

import (
	"bufio"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// skipsDir reports whether the walk of a module leaves out the directory:
// a hidden one, such as .git or .specs, a testdata fixture, or the root of
// another module.
func skipsDir(dir, name string) bool {
	return strings.HasPrefix(name, ".") || name == "testdata" || isModuleRoot(dir)
}

// packageDirs returns, sorted, every directory of the module rooted at root
// that holds a non-test Go file. Nested modules are left out.
func packageDirs(t *testing.T, root string) []string {
	t.Helper()

	var dirs []string
	err := filepath.WalkDir(root, func(dir string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		if dir != root && skipsDir(dir, entry.Name()) {
			return filepath.SkipDir
		}
		if len(goFilesIn(t, dir, false)) > 0 {
			dirs = append(dirs, dir)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}

	return dirs
}

// adapterModules returns, sorted, the root directory of every module of the
// repository other than the core.
func adapterModules(t *testing.T) []string {
	t.Helper()

	var modules []string
	err := filepath.WalkDir(".", func(dir string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() || dir == "." {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		if isModuleRoot(dir) {
			modules = append(modules, dir)
			return filepath.SkipDir
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}

	return modules
}

// markdownIn returns the path of every .md file directly in dir, and nothing
// when dir does not exist.
func markdownIn(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}

	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}

	return files
}

// documentedPackage is a package of the core with Markdown in its docs
// directory.
type documentedPackage struct {
	dir  string
	name string
}

// pages returns the Markdown files of the docs directory of the package.
func (p documentedPackage) pages(t *testing.T) []string {
	t.Helper()

	return markdownIn(t, filepath.Join(p.dir, "docs"))
}

// docGo returns the path of the doc.go of the package.
func (p documentedPackage) docGo() string {
	return filepath.Join(p.dir, "doc.go")
}

// testPackageDir returns the directory of the <package>test package that
// holds the test doubles of the package.
func (p documentedPackage) testPackageDir() string {
	return filepath.Join(p.dir, p.name+"test")
}

// documentedPackages returns every package of the core whose docs directory
// holds Markdown. It fails the test when there is none, since the checks
// would then verify nothing.
func documentedPackages(t *testing.T) []documentedPackage {
	t.Helper()

	var found []documentedPackage
	for _, dir := range packageDirs(t, ".") {
		if len(markdownIn(t, filepath.Join(dir, "docs"))) == 0 {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, "doc.go"), nil, parser.PackageClauseOnly)
		if err != nil {
			t.Fatalf("%s has a docs directory but its doc.go does not parse: %v", dir, err)
		}
		found = append(found, documentedPackage{dir: dir, name: parsed.Name.Name})
	}

	if len(found) == 0 {
		t.Fatalf("found no package of the core with Markdown in its docs directory: the discovery is broken")
	}

	return found
}

// exportedNames returns, sorted, the exported identifiers declared at the
// top level of the non-test Go files of dir: types, functions, variables and
// constants. Methods and fields are left out. A missing dir has none.
func exportedNames(t *testing.T, dir string) []string {
	t.Helper()

	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	declarations := topLevelDeclarations(t, dir)
	names := make([]string, 0, len(declarations))
	for _, declaration := range declarations {
		names = append(names, exportedNamesOf(declaration)...)
	}
	slices.Sort(names)

	return slices.Compact(names)
}

// topLevelDeclarations returns the top-level declarations of the non-test Go
// files of dir.
func topLevelDeclarations(t *testing.T, dir string) []ast.Decl {
	t.Helper()

	files := goFilesIn(t, dir, false)
	declarations := make([]ast.Decl, 0, len(files))
	for _, file := range files {
		declarations = append(declarations, parseGoFile(t, file).Decls...)
	}

	return declarations
}

// exportedNamesOf returns the exported names a top-level declaration
// introduces, leaving methods out.
func exportedNamesOf(declaration ast.Decl) []string {
	var names []string
	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		if declared.Recv == nil && declared.Name.IsExported() {
			names = append(names, declared.Name.Name)
		}
	case *ast.GenDecl:
		for _, spec := range declared.Specs {
			names = append(names, exportedSpecNames(spec)...)
		}
	}

	return names
}

// exportedSpecNames returns the exported names of a type, variable or
// constant spec.
func exportedSpecNames(spec ast.Spec) []string {
	var names []string
	switch declared := spec.(type) {
	case *ast.TypeSpec:
		if declared.Name.IsExported() {
			names = append(names, declared.Name.Name)
		}
	case *ast.ValueSpec:
		for _, name := range declared.Names {
			if name.IsExported() {
				names = append(names, name.Name)
			}
		}
	}

	return names
}

// sentinelErrors returns, sorted, the exported variables of the non-test Go
// files of dir whose name starts with Err.
func sentinelErrors(t *testing.T, dir string) []string {
	t.Helper()

	declarations := topLevelDeclarations(t, dir)
	names := make([]string, 0, len(declarations))
	for _, declaration := range declarations {
		names = append(names, sentinelErrorsOf(declaration)...)
	}
	slices.Sort(names)

	return names
}

// sentinelErrorsOf returns the names starting with Err of a var
// declaration.
func sentinelErrorsOf(declaration ast.Decl) []string {
	general, ok := declaration.(*ast.GenDecl)
	if !ok || general.Tok != token.VAR {
		return nil
	}

	var names []string
	for _, name := range exportedNamesOf(general) {
		if strings.HasPrefix(name, "Err") {
			names = append(names, name)
		}
	}

	return names
}

// readText returns the content of file.
func readText(t *testing.T, file string) string {
	t.Helper()

	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("reading %s: %v", file, err)
	}

	return string(content)
}

// wordPattern matches an identifier and the identifiers it is qualified
// with, such as ddd.Apply or dddtest.Handler.
var wordPattern = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*`)

// wordsIn returns the set of words of text: each identifier, and each
// qualified pair such as dddtest.Handler.
func wordsIn(text string) map[string]bool {
	words := map[string]bool{}
	for _, match := range wordPattern.FindAllString(text, -1) {
		parts := strings.Split(match, ".")
		for index, part := range parts {
			words[part] = true
			if index > 0 {
				words[parts[index-1]+"."+part] = true
			}
		}
	}

	return words
}

// documentationText returns the doc.go and the docs/*.md of the package,
// one after the other.
func documentationText(t *testing.T, pkg documentedPackage) string {
	t.Helper()

	pages := pkg.pages(t)
	texts := make([]string, 0, 1+len(pages))
	texts = append(texts, readText(t, pkg.docGo()))
	for _, page := range pages {
		texts = append(texts, readText(t, page))
	}

	return strings.Join(texts, "\n")
}

// packageDoc returns the text of the package doc comment of file.
func packageDoc(t *testing.T, file string) string {
	t.Helper()

	return parseGoFile(t, file).Doc.Text()
}

// docSection returns the lines of a doc comment under the heading
// "# <heading>", up to the next heading, and whether the heading exists.
func docSection(text, heading string) (string, bool) {
	_, after, found := strings.Cut("\n"+text, "\n# "+heading+"\n")
	if !found {
		return "", false
	}

	if next := strings.Index(after, "\n# "); next >= 0 {
		after = after[:next]
	}

	return after, true
}

// numberWords maps the words one to twenty to their values.
var numberWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
	"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20,
}

// countPattern matches a word followed by "values" or "sentinel errors",
// whatever spacing separates them.
var countPattern = regexp.MustCompile(`(?i)\b([a-z]+)\s+(values|sentinel\s+errors)\b`)

// errorCount is a number of errors spelled out in a text.
type errorCount struct {
	phrase string
	value  int
}

// errorCountsIn returns every number word between one and twenty that text
// puts before "values" or "sentinel errors".
func errorCountsIn(text string) []errorCount {
	var counts []errorCount
	for _, match := range countPattern.FindAllStringSubmatch(text, -1) {
		if value, ok := numberWords[strings.ToLower(match[1])]; ok {
			counts = append(counts, errorCount{phrase: strings.Join(strings.Fields(match[0]), " "), value: value})
		}
	}

	return counts
}

// changelogEntry returns the bullet of CHANGELOG.md that starts with the
// package name in backticks, with its continuation lines, or "" when there is
// none.
func changelogEntry(t *testing.T, name string) string {
	t.Helper()

	var entry []string
	inEntry := false
	scanner := bufio.NewScanner(strings.NewReader(readText(t, "CHANGELOG.md")))
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		startsItem := strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "#") || strings.TrimSpace(line) == ""
		if startsItem {
			inEntry = strings.HasPrefix(line, "- `"+name+"`")
		}
		if inEntry {
			entry = append(entry, line)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("reading CHANGELOG.md: %v", err)
	}

	return strings.Join(entry, "\n")
}

// snippet is a fenced block of Go in a Markdown file.
type snippet struct {
	line int
	code string
}

// goSnippets returns the ```go blocks of the Markdown text, each with the
// line of its opening fence.
func goSnippets(text string) []snippet {
	var snippets []snippet
	var current *snippet
	for index, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case current == nil && trimmed == "```go":
			current = &snippet{line: index + 1}
		case current != nil && trimmed == "```":
			snippets = append(snippets, *current)
			current = nil
		case current != nil:
			current.code += line + "\n"
		}
	}

	return snippets
}

// parseSnippet parses code as a Go file, then as the body of a function,
// then as a list of declarations, and returns the first that succeeds, or
// the error of the last.
func parseSnippet(code string) (*ast.File, error) {
	fset := token.NewFileSet()
	if parsed, err := parser.ParseFile(fset, "", code, 0); err == nil {
		return parsed, nil
	}
	if parsed, err := parser.ParseFile(fset, "", "package p; func _() {\n"+code+"\n}", 0); err == nil {
		return parsed, nil
	}

	return parser.ParseFile(fset, "", "package p\n"+code, 0)
}

// qualifiedSelectors returns every selector of the parsed snippet whose
// operand is one of the given package names, as "pkg.Name".
func qualifiedSelectors(parsed *ast.File, packages []string) []string {
	var selectors []string
	ast.Inspect(parsed, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if operand, ok := selector.X.(*ast.Ident); ok && slices.Contains(packages, operand.Name) {
			selectors = append(selectors, operand.Name+"."+selector.Sel.Name)
		}

		return true
	})

	return selectors
}

// glossaryTerms returns, lowercased, the words and phrases that the _Avoid_
// lines of GLOSSARY.md list, and the two-word phrases in which the rest of
// the glossary itself uses one of them, such as "go module".
func glossaryTerms(t *testing.T) (avoided []string, glossaryPhrases map[string]bool) {
	t.Helper()

	var definitions []string
	for line := range strings.SplitSeq(readText(t, "GLOSSARY.md"), "\n") {
		list, isAvoid := strings.CutPrefix(line, "_Avoid_:")
		if !isAvoid {
			definitions = append(definitions, line)
			continue
		}
		for term := range strings.SplitSeq(list, ",") {
			avoided = append(avoided, strings.Join(strings.Fields(strings.ToLower(term)), " "))
		}
	}
	slices.Sort(avoided)
	avoided = slices.Compact(avoided)

	if len(avoided) == 0 {
		t.Fatalf("GLOSSARY.md has no _Avoid_ line: the reading of the glossary is broken")
	}

	return avoided, phrasesUsing(strings.Join(definitions, "\n"), avoided)
}

// proseWord is a word of a text, lowercased, with the line it stands on.
type proseWord struct {
	text string
	line int
}

// proseWordPattern matches a run of letters and digits.
var proseWordPattern = regexp.MustCompile(`[\p{L}\p{N}]+`)

// proseWords returns the words of text, lowercased, with the line of each,
// counting from first.
func proseWords(text string, first int) []proseWord {
	found := proseWordPattern.FindAllStringIndex(text, -1)
	words := make([]proseWord, 0, len(found))
	line, last := first, 0
	for _, bounds := range found {
		line += strings.Count(text[last:bounds[0]], "\n")
		last = bounds[0]
		words = append(words, proseWord{text: strings.ToLower(text[bounds[0]:bounds[1]]), line: line})
	}

	return words
}

// termAt reports whether the words starting at index spell term.
func termAt(words []proseWord, index int, term string) bool {
	parts := strings.Fields(term)
	if index+len(parts) > len(words) {
		return false
	}
	for offset, part := range parts {
		if words[index+offset].text != part {
			return false
		}
	}

	return true
}

// phrasesUsing returns the two-word phrases of text made of a word and one
// of the terms after it.
func phrasesUsing(text string, terms []string) map[string]bool {
	phrases := map[string]bool{}
	words := proseWords(text, 1)
	for index := 1; index < len(words); index++ {
		for _, term := range terms {
			if termAt(words, index, term) {
				phrases[words[index-1].text+" "+term] = true
			}
		}
	}

	return phrases
}

// glossaryCheck holds what decides whether a word of the documentation is
// one the glossary says to avoid.
type glossaryCheck struct {
	avoided []string
	// glossaryPhrases are the phrases in which the glossary itself uses an
	// avoided word, such as "go module": there the word is the glossary's own.
	glossaryPhrases map[string]bool
	// identifiers are the exported identifiers of the core, lowercased: a
	// word that names one, such as registry for marshaling.Registry, is the
	// name of code, not a term of the glossary.
	identifiers map[string]bool
}

// avoidedUse is a word the glossary says to avoid, found in a file.
type avoidedUse struct {
	file string
	line int
	term string
}

// avoidedIn returns the avoided terms that text uses, text starting at line
// first of file.
func (c glossaryCheck) avoidedIn(file, text string, first int) []avoidedUse {
	var uses []avoidedUse
	words := proseWords(text, first)
	for index := range words {
		for _, term := range c.avoided {
			if termAt(words, index, term) && !c.excused(words, index, term) {
				uses = append(uses, avoidedUse{file: file, line: words[index].line, term: term})
			}
		}
	}

	return uses
}

// excused reports whether the term at index names an identifier of the core
// or stands in a phrase that the glossary itself uses.
func (c glossaryCheck) excused(words []proseWord, index int, term string) bool {
	if c.identifiers[term] {
		return true
	}

	return index > 0 && c.glossaryPhrases[words[index-1].text+" "+term]
}

// newGlossaryCheck reads the glossary and the exported identifiers of the
// core.
func newGlossaryCheck(t *testing.T) glossaryCheck {
	t.Helper()

	avoided, phrases := glossaryTerms(t)
	identifiers := map[string]bool{}
	for _, dir := range packageDirs(t, ".") {
		for _, name := range exportedNames(t, dir) {
			identifiers[strings.ToLower(name)] = true
		}
	}

	return glossaryCheck{avoided: avoided, glossaryPhrases: phrases, identifiers: identifiers}
}

// docComment is the text of a doc comment with the line it starts on.
type docComment struct {
	line int
	text string
}

// exportedDocComments returns the package doc comment of file and the doc
// comment of every exported declaration, method, field and interface method
// in it.
func exportedDocComments(t *testing.T, file string) []docComment {
	t.Helper()

	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}

	var comments []docComment
	ast.Inspect(parsed, func(node ast.Node) bool {
		if group := exportedDoc(node); group != nil {
			comments = append(comments, docComment{line: fset.Position(group.Pos()).Line, text: rawComment(group)})
		}

		return true
	})

	return comments
}

// rawComment returns the comment lines of group as written, one per line.
func rawComment(group *ast.CommentGroup) string {
	lines := make([]string, 0, len(group.List))
	for _, comment := range group.List {
		lines = append(lines, comment.Text)
	}

	return strings.Join(lines, "\n")
}

// exportedDoc returns the doc comment of node when node is a file with a
// package doc comment or declares something exported, and nil otherwise.
func exportedDoc(node ast.Node) *ast.CommentGroup {
	switch declared := node.(type) {
	case *ast.File:
		return declared.Doc
	case *ast.FuncDecl:
		return docIf(declared.Name.IsExported(), declared.Doc)
	case *ast.GenDecl:
		return docIf(slices.ContainsFunc(declared.Specs, func(spec ast.Spec) bool { return len(exportedSpecNames(spec)) > 0 }), declared.Doc)
	case *ast.TypeSpec:
		return docIf(declared.Name.IsExported(), declared.Doc)
	case *ast.ValueSpec:
		return docIf(len(exportedSpecNames(declared)) > 0, declared.Doc)
	case *ast.Field:
		return docIf(slices.ContainsFunc(declared.Names, (*ast.Ident).IsExported), declared.Doc)
	default:
		return nil
	}
}

// docIf returns group when exported is set, and nil otherwise.
func docIf(exported bool, group *ast.CommentGroup) *ast.CommentGroup {
	if exported {
		return group
	}

	return nil
}

// avoidedInPackage returns the avoided terms that the doc comments of the
// package in dir and the Markdown of its docs directory use.
func (c glossaryCheck) avoidedInPackage(t *testing.T, dir string) []avoidedUse {
	t.Helper()

	pages := markdownIn(t, filepath.Join(dir, "docs"))
	uses := make([]avoidedUse, 0, len(pages))
	for _, page := range pages {
		uses = append(uses, c.avoidedIn(page, readText(t, page), 1)...)
	}
	for _, file := range goFilesIn(t, dir, false) {
		for _, comment := range exportedDocComments(t, file) {
			uses = append(uses, c.avoidedIn(file, comment.text, comment.line)...)
		}
	}

	return uses
}

func TestDocumentation(t *testing.T) {
	t.Run("every exported identifier of a documented package, and of its test doubles package, is named in its doc.go or docs", func(t *testing.T) {
		for _, pkg := range documentedPackages(t) {
			words := wordsIn(documentationText(t, pkg))

			for _, name := range exportedNames(t, pkg.dir) {
				if !words[name] {
					t.Errorf("%s declares %s.%s, which neither %s nor %s/docs/*.md names; describe it there", pkg.dir, pkg.name, name, pkg.docGo(), pkg.dir)
				}
			}

			doubles := pkg.name + "test"
			for _, name := range exportedNames(t, pkg.testPackageDir()) {
				if !words[doubles+"."+name] {
					t.Errorf("%s declares %s.%s, which neither %s nor %s/docs/*.md names as %s.%s; describe it there", pkg.testPackageDir(), doubles, name, pkg.docGo(), pkg.dir, doubles, name)
				}
			}
		}
	})

	t.Run("the Errors section of doc.go links every sentinel error of the package", func(t *testing.T) {
		for _, pkg := range documentedPackages(t) {
			section, found := docSection(packageDoc(t, pkg.docGo()), "Errors")
			if !found {
				continue
			}

			for _, name := range sentinelErrors(t, pkg.dir) {
				if !strings.Contains(section, "["+name+"]") {
					t.Errorf("%s: the # Errors section does not link [%s]; add it to the list with the case it reports", pkg.docGo(), name)
				}
			}
		}
	})

	t.Run("every spelled-out count of values or sentinel errors in the docs and the changelog equals the number of sentinel errors", func(t *testing.T) {
		for _, pkg := range documentedPackages(t) {
			want := len(sentinelErrors(t, pkg.dir))

			texts := map[string]string{
				pkg.docGo():                         packageDoc(t, pkg.docGo()),
				"CHANGELOG.md entry of " + pkg.name: changelogEntry(t, pkg.name),
			}
			for _, page := range pkg.pages(t) {
				texts[page] = readText(t, page)
			}

			for source, text := range texts {
				for _, count := range errorCountsIn(text) {
					if count.value != want {
						t.Errorf("%s says %q, but %s declares %d sentinel errors; change the count to %d", source, count.phrase, pkg.dir, want, want)
					}
				}
			}
		}
	})

	t.Run("every go snippet of the docs parses and names only identifiers its package exports", func(t *testing.T) {
		for _, pkg := range documentedPackages(t) {
			doubles := pkg.name + "test"
			known := map[string]bool{}
			for _, name := range exportedNames(t, pkg.dir) {
				known[pkg.name+"."+name] = true
			}
			for _, name := range exportedNames(t, pkg.testPackageDir()) {
				known[doubles+"."+name] = true
			}

			for _, page := range pkg.pages(t) {
				for _, block := range goSnippets(readText(t, page)) {
					parsed, err := parseSnippet(block.code)
					if err != nil {
						t.Errorf("%s:%d: the go snippet parses neither as a file, a function body nor a list of declarations: %v; fix its syntax", page, block.line, err)
						continue
					}

					for _, selector := range qualifiedSelectors(parsed, []string{pkg.name, doubles}) {
						if !known[selector] {
							t.Errorf("%s:%d: the go snippet uses %s, which the package does not export; rename it to an identifier that exists", page, block.line, selector)
						}
					}
				}
			}
		}
	})

	t.Run("no doc.go, docs page or doc comment of the core or an adapter uses a word the glossary says to avoid", func(t *testing.T) {
		check := newGlossaryCheck(t)

		dirs := packageDirs(t, ".")
		for _, module := range adapterModules(t) {
			dirs = append(dirs, packageDirs(t, module)...)
		}

		for _, dir := range dirs {
			for _, use := range check.avoidedInPackage(t, dir) {
				t.Errorf("%s:%d: uses %q, which GLOSSARY.md says to avoid; use the glossary term instead", use.file, use.line, use.term)
			}
		}
	})

	t.Run("the glossary check reads the avoided words and the excuses it allows", func(t *testing.T) {
		check := newGlossaryCheck(t)

		for _, term := range []string{"framework", "module", "registry", "service locator"} {
			if !slices.Contains(check.avoided, term) {
				t.Errorf("the avoided words read from GLOSSARY.md lack %q: the reading of the glossary is broken", term)
			}
		}
		if !check.glossaryPhrases["go module"] {
			t.Errorf("the phrases of GLOSSARY.md lack %q, which its definition of the core uses: the reading of the glossary is broken", "go module")
		}
		if got := len(check.avoidedIn("probe", "a platform, then a\nservice locator", 1)); got != 2 {
			t.Errorf("the glossary check finds %d avoided words in a probe that holds 2: the matching is broken", got)
		}
		if got := len(errorCountsIn("one of twelve\nvalues, and four sentinel errors")); got != 2 {
			t.Errorf("the count reader finds %d counts in a probe that holds 2: the matching is broken", got)
		}
	})
}
