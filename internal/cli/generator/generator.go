// Package generator implements deterministic AST-based compile-time discovery and
// Go source generation for Astra's central registration manifest (internal/registry/registry_gen.go).
package generator

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/cli/runner"
)

// GeneratedRelativePath is the repository-relative path of the generated registry file.
const GeneratedRelativePath = "internal/registry/registry_gen.go"

var numericEventFilePattern = regexp.MustCompile(`^(\d+)\.go$`)

// CommandEntry describes a discovered command constructor function.
type CommandEntry struct {
	Category   string
	Package    string
	ImportPath string
	FuncName   string
	File       string
}

// EventEntry describes a discovered numbered event handler constructor function.
type EventEntry struct {
	EventName  string
	Package    string
	ImportPath string
	FuncName   string
	Order      int
	File       string
}

// MiddlewareEntry describes a discovered middleware registration constructor function.
type MiddlewareEntry struct {
	Scope      string
	Package    string
	ImportPath string
	FuncName   string
	File       string
}

// ModuleEntry describes a discovered feature module constructor function.
type ModuleEntry struct {
	Name       string
	Package    string
	ImportPath string
	FuncName   string
	File       string
}

// Manifest contains all deterministically discovered Astra registrations.
type Manifest struct {
	Commands   []CommandEntry
	Events     []EventEntry
	Middleware []MiddlewareEntry
	Modules    []ModuleEntry
}

// Discover scans internal/{commands,events,middleware,modules} under root using Go's AST parser.
func Discover(root string) (Manifest, error) {
	var m Manifest
	var err error

	if m.Commands, err = discoverCommands(root); err != nil {
		return Manifest{}, err
	}
	if m.Events, err = discoverEvents(root); err != nil {
		return Manifest{}, err
	}
	if m.Middleware, err = discoverMiddleware(root); err != nil {
		return Manifest{}, err
	}
	if m.Modules, err = discoverModules(root); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func discoverCommands(root string) ([]CommandEntry, error) {
	base := filepath.Join(root, "internal", "commands")
	dirs, err := listSubdirs(base)
	if err != nil {
		return nil, err
	}

	var out []CommandEntry
	for _, cat := range dirs {
		dirPath := filepath.Join(base, cat)
		files, err := listGoSourceFiles(dirPath)
		if err != nil {
			return nil, err
		}
		seenFuncs := make(map[string]bool)
		for _, file := range files {
			pkgName, fn, err := findConstructor(filepath.Join(dirPath, file), isCommandReturnType)
			if err != nil {
				return nil, err
			}
			if seenFuncs[fn] {
				return nil, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate command constructor %s in %s", fn, cat))
			}
			seenFuncs[fn] = true
			out = append(out, CommandEntry{
				Category:   cat,
				Package:    pkgName,
				ImportPath: runner.ModulePath + "/internal/commands/" + cat,
				FuncName:   fn,
				File:       filepath.ToSlash(filepath.Join("internal/commands", cat, file)),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].FuncName < out[j].FuncName
	})
	return out, nil
}

func discoverEvents(root string) ([]EventEntry, error) {
	base := filepath.Join(root, "internal", "events")
	dirs, err := listSubdirs(base)
	if err != nil {
		return nil, err
	}

	var out []EventEntry
	for _, eventName := range dirs {
		dirPath := filepath.Join(base, eventName)
		files, err := listGoSourceFiles(dirPath)
		if err != nil {
			return nil, err
		}
		seenOrders := make(map[int]string)
		for _, file := range files {
			matches := numericEventFilePattern.FindStringSubmatch(file)
			if matches == nil {
				return nil, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("event handler file %s/%s must use a numeric filename (e.g. 001.go)", eventName, file))
			}
			order, err := strconv.Atoi(matches[1])
			if err != nil || order <= 0 {
				return nil, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("event handler file %s/%s must have a positive numeric priority", eventName, file))
			}
			if prev, dup := seenOrders[order]; dup {
				return nil, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate event priority %d in %s (%s and %s)", order, eventName, prev, file))
			}
			seenOrders[order] = file

			pkgName, fn, err := findConstructor(filepath.Join(dirPath, file), isEventHandlerReturnType)
			if err != nil {
				return nil, err
			}
			out = append(out, EventEntry{
				EventName:  eventName,
				Package:    pkgName,
				ImportPath: runner.ModulePath + "/internal/events/" + eventName,
				FuncName:   fn,
				Order:      order,
				File:       filepath.ToSlash(filepath.Join("internal/events", eventName, file)),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].EventName != out[j].EventName {
			return out[i].EventName < out[j].EventName
		}
		return out[i].Order > out[j].Order
	})
	return out, nil
}

func discoverMiddleware(root string) ([]MiddlewareEntry, error) {
	base := filepath.Join(root, "internal", "middleware")
	dirs, err := listSubdirs(base)
	if err != nil {
		return nil, err
	}

	var out []MiddlewareEntry
	for _, scope := range dirs {
		if scope != "global" && scope != "category" && scope != "command" {
			return nil, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("invalid middleware scope directory %q: must be global, category, or command", scope))
		}
		dirPath := filepath.Join(base, scope)
		files, err := listGoSourceFiles(dirPath)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			pkgName, fn, err := findConstructor(filepath.Join(dirPath, file), isMiddlewareReturnType)
			if err != nil {
				return nil, err
			}
			out = append(out, MiddlewareEntry{
				Scope:      scope,
				Package:    pkgName,
				ImportPath: runner.ModulePath + "/internal/middleware/" + scope,
				FuncName:   fn,
				File:       filepath.ToSlash(filepath.Join("internal/middleware", scope, file)),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].FuncName < out[j].FuncName
	})
	return out, nil
}

func discoverModules(root string) ([]ModuleEntry, error) {
	base := filepath.Join(root, "internal", "modules")
	dirs, err := listSubdirs(base)
	if err != nil {
		return nil, err
	}

	var out []ModuleEntry
	for _, name := range dirs {
		dirPath := filepath.Join(base, name)
		files, err := listGoSourceFiles(dirPath)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			pkgName, fn, err := findConstructor(filepath.Join(dirPath, file), isModuleReturnType)
			if err != nil {
				return nil, err
			}
			out = append(out, ModuleEntry{
				Name:       name,
				Package:    pkgName,
				ImportPath: runner.ModulePath + "/internal/modules/" + name,
				FuncName:   fn,
				File:       filepath.ToSlash(filepath.Join("internal/modules", name, file)),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].FuncName < out[j].FuncName
	})
	return out, nil
}

// Render generates deterministic, gofmt-formatted Go source for internal/registry/registry_gen.go.
func Render(m Manifest) ([]byte, error) {
	type imp struct {
		alias string
		path  string
	}
	importsByPath := make(map[string]string)
	addImport := func(alias, importPath string) string {
		if existing, ok := importsByPath[importPath]; ok {
			return existing
		}
		importsByPath[importPath] = alias
		return alias
	}

	addImport("app", runner.ModulePath+"/internal/app")
	if len(m.Events) > 0 {
		addImport("events", runner.ModulePath+"/internal/framework/events")
	}

	cmdAliases := make([]string, len(m.Commands))
	for i, c := range m.Commands {
		cmdAliases[i] = addImport("cmd_"+c.Category, c.ImportPath)
	}
	evAliases := make([]string, len(m.Events))
	for i, e := range m.Events {
		evAliases[i] = addImport("ev_"+e.EventName, e.ImportPath)
	}
	mwAliases := make([]string, len(m.Middleware))
	for i, mw := range m.Middleware {
		mwAliases[i] = addImport("mw_"+mw.Scope, mw.ImportPath)
	}
	modAliases := make([]string, len(m.Modules))
	for i, mod := range m.Modules {
		modAliases[i] = addImport("mod_"+mod.Name, mod.ImportPath)
	}

	sortedImports := make([]imp, 0, len(importsByPath))
	for p, a := range importsByPath {
		sortedImports = append(sortedImports, imp{alias: a, path: p})
	}
	sort.Slice(sortedImports, func(i, j int) bool {
		return sortedImports[i].path < sortedImports[j].path
	})

	var buf bytes.Buffer
	buf.WriteString("// Code generated by astra-cli; DO NOT EDIT.\n\n")
	buf.WriteString("// Package registry provides the deterministically generated compile-time registration manifest.\n")
	buf.WriteString("package registry\n\n")
	buf.WriteString("import (\n")
	for _, im := range sortedImports {
		fmt.Fprintf(&buf, "\t%s %q\n", im.alias, im.path)
	}
	buf.WriteString(")\n\n")
	buf.WriteString("// RegisterAll registers all discovered commands, events, middleware, and modules.\n")
	buf.WriteString("func RegisterAll(targets app.Targets) error {\n")

	for i, mw := range m.Middleware {
		fmt.Fprintf(&buf, "\tif err := targets.Middleware.Register(%s.%s()); err != nil {\n\t\treturn err\n\t}\n", mwAliases[i], mw.FuncName)
	}
	for i, c := range m.Commands {
		fmt.Fprintf(&buf, "\tif err := targets.Commands.Register(%s.%s()); err != nil {\n\t\treturn err\n\t}\n", cmdAliases[i], c.FuncName)
	}
	for i, e := range m.Events {
		fmt.Fprintf(&buf, "\tif err := events.Register(targets.Events, %s.%s()); err != nil {\n\t\treturn err\n\t}\n", evAliases[i], e.FuncName)
	}
	for i, mod := range m.Modules {
		fmt.Fprintf(&buf, "\tif err := targets.Modules.Register(%s.%s()); err != nil {\n\t\treturn err\n\t}\n", modAliases[i], mod.FuncName)
	}
	if len(m.Middleware) == 0 && len(m.Commands) == 0 && len(m.Events) == 0 && len(m.Modules) == 0 {
		buf.WriteString("\t_ = targets\n")
	}

	buf.WriteString("\treturn nil\n}\n")

	return format.Source(buf.Bytes())
}

var renderManifest = Render

// Generate discovers components and either writes internal/registry/registry_gen.go or, when
// checkOnly is true, verifies that the existing generated file matches byte-for-byte.
func Generate(root string, checkOnly bool) (changed bool, manifest Manifest, err error) {
	manifest, err = Discover(root)
	if err != nil {
		return false, Manifest{}, err
	}
	rendered, err := renderManifest(manifest)
	if err != nil {
		return false, manifest, apperr.Wrap(apperr.CategoryInternal, "format generated registry", err)
	}

	outPath := filepath.Join(root, filepath.FromSlash(GeneratedRelativePath))
	existing, readErr := os.ReadFile(outPath) // #nosec G304 -- generated registry path inside project root
	if readErr == nil && bytes.Equal(existing, rendered) {
		return false, manifest, nil
	}

	if checkOnly {
		return true, manifest, apperr.New(apperr.CategoryValidation, "generated registry is stale or missing; run 'astra-cli generate'")
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o750); err != nil {
		return false, manifest, err
	}
	if err := os.WriteFile(outPath, rendered, 0o600); err != nil {
		return false, manifest, err
	}
	return true, manifest, nil
}

func listSubdirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

func listGoSourceFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	return files, nil
}

func findConstructor(filePath string, matcher func(ast.Expr) bool) (pkgName, funcName string, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, nil, 0)
	if err != nil {
		return "", "", apperr.Wrap(apperr.CategoryRegistration, fmt.Sprintf("parse %s", filePath), err)
	}

	var matched []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !fn.Name.IsExported() {
			continue
		}
		if fn.Type.Params != nil && len(fn.Type.Params.List) > 0 {
			continue
		}
		if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 || len(fn.Type.Results.List[0].Names) > 1 {
			continue
		}
		if matcher(fn.Type.Results.List[0].Type) {
			matched = append(matched, fn.Name.Name)
		}
	}

	if len(matched) == 0 {
		return "", "", apperr.New(apperr.CategoryRegistration, fmt.Sprintf("no exported registration constructor found in %s", filePath))
	}
	if len(matched) > 1 {
		return "", "", apperr.New(apperr.CategoryRegistration, fmt.Sprintf("multiple registration constructors (%s) found in %s", strings.Join(matched, ", "), filePath))
	}
	return file.Name.Name, matched[0], nil
}

func isSelectorType(expr ast.Expr, selName string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == selName
}

func isCommandReturnType(expr ast.Expr) bool {
	return isSelectorType(expr, "Command")
}

func isMiddlewareReturnType(expr ast.Expr) bool {
	return isSelectorType(expr, "Registration")
}

func isModuleReturnType(expr ast.Expr) bool {
	return isSelectorType(expr, "Module")
}

func isEventHandlerReturnType(expr ast.Expr) bool {
	idx, ok := expr.(*ast.IndexExpr)
	if !ok {
		return false
	}
	return isSelectorType(idx.X, "Handler")
}
