package goservicepatterns

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MaxFileSize is the maximum allowed size in bytes for a single Go source file (2 MiB).
const MaxFileSize = 2 * 1024 * 1024

// MaxFiles is the maximum number of Go files scanned in a single invocation.
const MaxFiles = 10000

// ErrorCode identifies the machine-readable class of a library error.
const (
	CodeUsageError  = "USAGE_ERROR"
	CodeSyntaxError = "SYNTAX_ERROR"
	CodeSizeLimit   = "SIZE_LIMIT"
	CodeIOError     = "IO_ERROR"
)

// Error is the base structured error returned by goservicepatterns.
type Error struct {
	Code    string
	Message string
	Err     error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the underlying error if present.
func (e *Error) Unwrap() error {
	return e.Err
}

var (
	// ErrUsage indicates invalid CLI flags, rules, severity, or missing arguments.
	ErrUsage = &Error{Code: CodeUsageError, Message: "invalid usage"}
	// ErrSyntax indicates that a scanned Go file could not be parsed.
	ErrSyntax = &Error{Code: CodeSyntaxError, Message: "go syntax error"}
	// ErrSizeLimit indicates that a file or directory exceeded enforced limits.
	ErrSizeLimit = &Error{Code: CodeSizeLimit, Message: "input exceeds size limit"}
)

func newError(base *Error, msg string, err error) *Error {
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return &Error{
		Code:    base.Code,
		Message: msg,
		Err:     err,
	}
}

// Is checks if target matches the error code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	return e.Code == t.Code
}

// Severity represents the impact level of a finding.
type Severity string

const (
	// SeverityLow is for style/operational hygiene findings such as unstructured logs.
	SeverityLow Severity = "low"
	// SeverityMed is for timeout and context propagation issues.
	SeverityMed Severity = "med"
	// SeverityHigh is for shutdown blockers and goroutine leaks.
	SeverityHigh Severity = "high"
)

// SeverityRank returns a numeric rank for comparing severities.
func SeverityRank(s Severity) (int, error) {
	switch s {
	case SeverityLow:
		return 1, nil
	case SeverityMed:
		return 2, nil
	case SeverityHigh:
		return 3, nil
	default:
		return 0, newError(ErrUsage, fmt.Sprintf("invalid severity %q (expected low, med, or high)", string(s)), nil)
	}
}

// RuleID constants for SK033.
const (
	RuleR01 = "SK033-R01"
	RuleR02 = "SK033-R02"
	RuleR03 = "SK033-R03"
	RuleR04 = "SK033-R04"
	RuleR05 = "SK033-R05"
	RuleR06 = "SK033-R06"
	RuleR07 = "SK033-R07"
)

// RuleSpec defines metadata for a check rule.
type RuleSpec struct {
	ID          string
	Severity    Severity
	Title       string
	Description string
	Fix         string
}

var allRuleSpecs = []RuleSpec{
	{
		ID:          RuleR01,
		Severity:    SeverityHigh,
		Title:       "http.Server missing ReadHeaderTimeout or IdleTimeout",
		Description: "http.Server composite literal must configure both ReadHeaderTimeout and IdleTimeout to prevent slowloris and idle connection exhaustion.",
		Fix:         "Set ReadHeaderTimeout (e.g. 5*time.Second) and IdleTimeout (e.g. 60*time.Second) on &http.Server{}.",
	},
	{
		ID:          RuleR02,
		Severity:    SeverityMed,
		Title:       "http.Client without Timeout or use of http.DefaultClient",
		Description: "Outbound HTTP calls using http.DefaultClient, http.Get/Post/Head/PostForm, or &http.Client{} without Timeout can block indefinitely.",
		Fix:         "Create an explicit &http.Client{Timeout: 10 * time.Second} and pass request contexts with NewRequestWithContext.",
	},
	{
		ID:          RuleR03,
		Severity:    SeverityHigh,
		Title:       "Unowned goroutine (go func without WaitGroup or errgroup)",
		Description: "Spawning raw go func(...) without tracking completion in a sync.WaitGroup or errgroup.Group leaks goroutines and breaks graceful shutdown.",
		Fix:         "Use errgroup.WithContext(ctx) and g.Go(func() error { ... }) or track the goroutine with sync.WaitGroup.",
	},
	{
		ID:          RuleR04,
		Severity:    SeverityHigh,
		Title:       "HTTP server started without signal.NotifyContext or Shutdown",
		Description: "Starting an HTTP server without signal.NotifyContext and srv.Shutdown(ctx) drops in-flight requests on SIGINT/SIGTERM.",
		Fix:         "Use signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM) and call srv.Shutdown(shutdownCtx) on cancellation.",
	},
	{
		ID:          RuleR05,
		Severity:    SeverityMed,
		Title:       "context.Background() or context.TODO() inside HTTP handler",
		Description: "Using context.Background() or context.TODO() inside an HTTP handler detaches downstream calls from request cancellation and deadlines.",
		Fix:         "Propagate r.Context() from the *http.Request parameter to downstream operations.",
	},
	{
		ID:          RuleR06,
		Severity:    SeverityLow,
		Title:       "Unstructured logging via log or fmt.Print* instead of slog",
		Description: "Calls to standard log.Print*/Fatal*/Panic* or fmt.Print* emit unstructured text without levels or machine-readable attributes.",
		Fix:         "Use log/slog (e.g. slog.InfoContext, slog.ErrorContext) with structured key-value attributes.",
	},
	{
		ID:          RuleR07,
		Severity:    SeverityMed,
		Title:       "errgroup.Group used without errgroup.WithContext",
		Description: "Instantiating errgroup.Group directly without errgroup.WithContext does not cancel sibling tasks when one goroutine fails.",
		Fix:         "Initialize the group with g, ctx := errgroup.WithContext(parentCtx).",
	},
}

// Rules returns a copy of all supported rule specifications in deterministic order.
func Rules() []RuleSpec {
	out := make([]RuleSpec, len(allRuleSpecs))
	copy(out, allRuleSpecs)
	return out
}

// Finding represents a single rule violation in a Go file.
type Finding struct {
	Rule     string   `json:"rule"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix"`
}

// Summary aggregates counts of findings by severity and rule.
type Summary struct {
	FilesScanned int            `json:"files_scanned"`
	Total        int            `json:"total"`
	BySeverity   map[string]int `json:"by_severity"`
	ByRule       map[string]int `json:"by_rule"`
}

// Report contains the ordered list of findings and summary statistics.
type Report struct {
	Findings []Finding `json:"findings"`
	Summary  Summary   `json:"summary"`
}

// Options configures a scan run.
type Options struct {
	MinSeverity Severity
	Rules       []string
}

// Validate normalizes and validates Options, returning the active rule map and minimum severity rank.
func (o Options) Validate() (map[string]RuleSpec, int, error) {
	minSev := o.MinSeverity
	if minSev == "" {
		minSev = SeverityLow
	}
	minRank, err := SeverityRank(minSev)
	if err != nil {
		return nil, 0, err
	}

	known := make(map[string]RuleSpec, len(allRuleSpecs))
	for _, r := range allRuleSpecs {
		known[r.ID] = r
	}

	active := make(map[string]RuleSpec)
	if len(o.Rules) == 0 {
		for k, v := range known {
			active[k] = v
		}
	} else {
		for _, raw := range o.Rules {
			for _, part := range strings.Split(raw, ",") {
				id := strings.TrimSpace(part)
				if id == "" {
					continue
				}
				spec, ok := known[id]
				if !ok {
					return nil, 0, newError(ErrUsage, fmt.Sprintf("unknown rule ID %q", id), nil)
				}
				active[id] = spec
			}
		}
		if len(active) == 0 {
			return nil, 0, newError(ErrUsage, "no valid rules selected", nil)
		}
	}

	return active, minRank, nil
}

// CheckPath scans a file or directory for Go service pattern issues.
func CheckPath(targetPath string, opts Options) (Report, error) {
	if strings.TrimSpace(targetPath) == "" {
		return Report{}, newError(ErrUsage, "target path is required", nil)
	}
	activeRules, minRank, err := opts.Validate()
	if err != nil {
		return Report{}, err
	}

	info, err := os.Stat(targetPath)
	if err != nil {
		return Report{}, newError(ErrUsage, fmt.Sprintf("cannot access path %q", targetPath), err)
	}

	var files []string
	baseDir := targetPath
	if !info.IsDir() {
		if !strings.HasSuffix(targetPath, ".go") {
			return Report{}, newError(ErrUsage, "target file must be a .go file", nil)
		}
		files = append(files, targetPath)
		baseDir = filepath.Dir(targetPath)
	} else {
		err = filepath.WalkDir(targetPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				name := d.Name()
				if name == "vendor" || name == "testdata" || (strings.HasPrefix(name, ".") && p != targetPath) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(d.Name(), ".go") && !strings.HasSuffix(d.Name(), "_test.go") {
				files = append(files, p)
				if len(files) > MaxFiles {
					return newError(ErrSizeLimit, fmt.Sprintf("exceeded maximum file count (%d)", MaxFiles), nil)
				}
			}
			return nil
		})
		if err != nil {
			var libErr *Error
			if errors.As(err, &libErr) {
				return Report{}, libErr
			}
			return Report{}, newError(ErrUsage, "error walking directory", err)
		}
	}

	sort.Strings(files)

	var allFindings []Finding
	for _, fpath := range files {
		finfo, statErr := os.Stat(fpath)
		if statErr != nil {
			return Report{}, newError(ErrUsage, fmt.Sprintf("cannot stat %q", fpath), statErr)
		}
		if finfo.Size() > MaxFileSize {
			return Report{}, newError(ErrSizeLimit, fmt.Sprintf("file %q exceeds %d bytes", filepath.Base(fpath), MaxFileSize), nil)
		}
		src, readErr := os.ReadFile(fpath)
		if readErr != nil {
			return Report{}, newError(ErrUsage, fmt.Sprintf("cannot read %q", filepath.Base(fpath)), readErr)
		}

		displayPath := normalizeDisplayPath(baseDir, targetPath, fpath, info.IsDir())
		fileFindings, parseErr := analyzeSource(displayPath, src, activeRules, minRank)
		if parseErr != nil {
			return Report{}, parseErr
		}
		allFindings = append(allFindings, fileFindings...)
	}

	sortFindings(allFindings)
	return buildReport(len(files), allFindings), nil
}

// CheckSource analyzes in-memory Go source code and returns a Report.
func CheckSource(filename string, src []byte, opts Options) (Report, error) {
	if len(src) > MaxFileSize {
		return Report{}, newError(ErrSizeLimit, fmt.Sprintf("source exceeds %d bytes", MaxFileSize), nil)
	}
	if strings.TrimSpace(filename) == "" {
		filename = "input.go"
	}
	activeRules, minRank, err := opts.Validate()
	if err != nil {
		return Report{}, err
	}
	findings, err := analyzeSource(filepath.ToSlash(filename), src, activeRules, minRank)
	if err != nil {
		return Report{}, err
	}
	sortFindings(findings)
	return buildReport(1, findings), nil
}

func normalizeDisplayPath(baseDir, targetPath, filePath string, isDir bool) string {
	if !isDir {
		return filepath.ToSlash(filepath.Base(filePath))
	}
	rel, err := filepath.Rel(baseDir, filePath)
	if err != nil {
		return filepath.ToSlash(filePath)
	}
	return filepath.ToSlash(rel)
}

func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		if findings[i].Rule != findings[j].Rule {
			return findings[i].Rule < findings[j].Rule
		}
		return findings[i].Message < findings[j].Message
	})
}

func buildReport(filesScanned int, findings []Finding) Report {
	if findings == nil {
		findings = []Finding{}
	}
	bySev := map[string]int{
		string(SeverityHigh): 0,
		string(SeverityMed):  0,
		string(SeverityLow):  0,
	}
	byRule := make(map[string]int, len(allRuleSpecs))
	for _, r := range allRuleSpecs {
		byRule[r.ID] = 0
	}
	for _, f := range findings {
		bySev[string(f.Severity)]++
		byRule[f.Rule]++
	}
	return Report{
		Findings: findings,
		Summary: Summary{
			FilesScanned: filesScanned,
			Total:        len(findings),
			BySeverity:   bySev,
			ByRule:       byRule,
		},
	}
}

// FormatJSON writes the report as deterministic indented JSON.
func FormatJSON(w io.Writer, rep Report) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

// FormatMarkdown writes the report as a deterministic Markdown summary and findings table.
func FormatMarkdown(w io.Writer, rep Report) error {
	var buf bytes.Buffer
	buf.WriteString("# Go Service Patterns Report\n\n")
	fmt.Fprintf(&buf, "- Files scanned: %d\n", rep.Summary.FilesScanned)
	fmt.Fprintf(&buf, "- Total findings: %d (high: %d, med: %d, low: %d)\n\n",
		rep.Summary.Total,
		rep.Summary.BySeverity[string(SeverityHigh)],
		rep.Summary.BySeverity[string(SeverityMed)],
		rep.Summary.BySeverity[string(SeverityLow)],
	)
	if len(rep.Findings) == 0 {
		buf.WriteString("No findings detected.\n")
		_, err := w.Write(buf.Bytes())
		return err
	}
	buf.WriteString("| Rule | Severity | Location | Message | Fix |\n")
	buf.WriteString("|---|---|---|---|---|\n")
	for _, f := range rep.Findings {
		fmt.Fprintf(&buf, "| %s | %s | %s:%d | %s | %s |\n",
			f.Rule, f.Severity, f.File, f.Line, escapeMD(f.Message), escapeMD(f.Fix))
	}
	_, err := w.Write(buf.Bytes())
	return err
}

func escapeMD(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}

func analyzeSource(displayPath string, src []byte, activeRules map[string]RuleSpec, minRank int) ([]Finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, displayPath, src, parser.ParseComments)
	if err != nil {
		return nil, newError(ErrSyntax, fmt.Sprintf("syntax error in %s", displayPath), err)
	}

	var findings []Finding
	addFinding := func(ruleID string, pos token.Pos, customMsg string) {
		spec, ok := activeRules[ruleID]
		if !ok {
			return
		}
		rank, _ := SeverityRank(spec.Severity)
		if rank < minRank {
			return
		}
		line := fset.Position(pos).Line
		msg := spec.Title
		if customMsg != "" {
			msg = customMsg
		}
		findings = append(findings, Finding{
			Rule:     ruleID,
			File:     displayPath,
			Line:     line,
			Severity: spec.Severity,
			Message:  msg,
			Fix:      spec.Fix,
		})
	}

	// File-level state for R04 (server lifecycle) and R07 (errgroup)
	var (
		serverStartPos     token.Pos
		hasSignalNotifyCtx bool
		hasServerShutdown  bool
		hasErrgroupWithCtx bool
		errgroupDirectPos  []token.Pos
	)

	// Pre-scan file for signal.NotifyContext, .Shutdown(, and errgroup.WithContext(
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if isPkgCall(x.Fun, "signal", "NotifyContext") || isPkgCall(x.Fun, "signal", "Notify") {
				hasSignalNotifyCtx = true
			}
			if isMethodCall(x.Fun, "Shutdown") {
				hasServerShutdown = true
			}
			if isPkgCall(x.Fun, "errgroup", "WithContext") {
				hasErrgroupWithCtx = true
			}
			if serverStartPos == token.NoPos {
				if isPkgCall(x.Fun, "http", "ListenAndServe") || isPkgCall(x.Fun, "http", "ListenAndServeTLS") ||
					isMethodCall(x.Fun, "ListenAndServe") || isMethodCall(x.Fun, "ListenAndServeTLS") ||
					isMethodCall(x.Fun, "Serve") || isMethodCall(x.Fun, "ServeTLS") {
					serverStartPos = x.Pos()
				}
			}
		case *ast.CompositeLit:
			if isSelectorType(x.Type, "errgroup", "Group") {
				errgroupDirectPos = append(errgroupDirectPos, x.Pos())
			}
		case *ast.ValueSpec:
			if isSelectorType(x.Type, "errgroup", "Group") {
				errgroupDirectPos = append(errgroupDirectPos, x.Pos())
			}
		}
		return true
	})

	if serverStartPos != token.NoPos && (!hasSignalNotifyCtx || !hasServerShutdown) {
		addFinding(RuleR04, serverStartPos, "HTTP server started without signal.NotifyContext and srv.Shutdown")
	}

	if !hasErrgroupWithCtx {
		for _, pos := range errgroupDirectPos {
			addFinding(RuleR07, pos, "errgroup.Group instantiated without errgroup.WithContext")
		}
	}

	// Inspect declarations and statements
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			checkCompositeLit(x, addFinding)
		case *ast.CallExpr:
			checkCallExpr(x, addFinding)
		case *ast.SelectorExpr:
			if isSelectorIdent(x, "http", "DefaultClient") {
				addFinding(RuleR02, x.Pos(), "direct use of http.DefaultClient without explicit timeout")
			}
		case *ast.FuncDecl:
			inspectFunctionBody(x.Type, x.Body, addFinding)
		case *ast.FuncLit:
			inspectFunctionBody(x.Type, x.Body, addFinding)
		}
		return true
	})

	return findings, nil
}

func checkCompositeLit(lit *ast.CompositeLit, addFinding func(string, token.Pos, string)) {
	if isSelectorType(lit.Type, "http", "Server") {
		hasReadHeader := false
		hasRead := false
		hasIdle := false
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			ident, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch ident.Name {
			case "ReadHeaderTimeout":
				if !isZeroLiteral(kv.Value) {
					hasReadHeader = true
				}
			case "ReadTimeout":
				if !isZeroLiteral(kv.Value) {
					hasRead = true
				}
			case "IdleTimeout":
				if !isZeroLiteral(kv.Value) {
					hasIdle = true
				}
			}
		}
		if (!hasReadHeader && !hasRead) || !hasIdle {
			addFinding(RuleR01, lit.Pos(), "http.Server missing ReadHeaderTimeout or IdleTimeout")
		}
	}

	if isSelectorType(lit.Type, "http", "Client") {
		hasTimeout := false
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			ident, ok := kv.Key.(*ast.Ident)
			if ok && ident.Name == "Timeout" && !isZeroLiteral(kv.Value) {
				hasTimeout = true
			}
		}
		if !hasTimeout {
			addFinding(RuleR02, lit.Pos(), "http.Client composite literal missing Timeout field")
		}
	}
}

func checkCallExpr(call *ast.CallExpr, addFinding func(string, token.Pos, string)) {
	// R01: bare http.ListenAndServe / http.ListenAndServeTLS
	if isPkgCall(call.Fun, "http", "ListenAndServe") || isPkgCall(call.Fun, "http", "ListenAndServeTLS") {
		addFinding(RuleR01, call.Pos(), "http.ListenAndServe used directly without http.Server timeouts")
	}

	// R02: package-level http.Get / Post / PostForm / Head use DefaultClient
	if isPkgCall(call.Fun, "http", "Get") || isPkgCall(call.Fun, "http", "Post") ||
		isPkgCall(call.Fun, "http", "PostForm") || isPkgCall(call.Fun, "http", "Head") {
		addFinding(RuleR02, call.Pos(), "package-level http helper uses http.DefaultClient without Timeout")
	}

	// R06: log.* or fmt.Print*
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if pkgIdent, ok := sel.X.(*ast.Ident); ok {
			pkg := pkgIdent.Name
			fn := sel.Sel.Name
			if pkg == "log" && (strings.HasPrefix(fn, "Print") || strings.HasPrefix(fn, "Fatal") || strings.HasPrefix(fn, "Panic")) {
				addFinding(RuleR06, call.Pos(), fmt.Sprintf("unstructured logging via log.%s instead of log/slog", fn))
			}
			if pkg == "fmt" && (fn == "Print" || fn == "Printf" || fn == "Println") {
				addFinding(RuleR06, call.Pos(), fmt.Sprintf("unstructured output via fmt.%s instead of log/slog", fn))
			}
		}
	}
}

func inspectFunctionBody(fnType *ast.FuncType, body *ast.BlockStmt, addFinding func(string, token.Pos, string)) {
	if body == nil {
		return
	}

	isHandler := isHTTPHandlerSignature(fnType)
	hasWaitGroup := bodyUsesWaitGroup(body) || paramsHaveWaitGroup(fnType)

	// Inspect direct statements inside this function body without descending into nested FuncLits
	var walkStmts func(ast.Node) bool
	walkStmts = func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		switch stmt := n.(type) {
		case *ast.GoStmt:
			if _, isAnon := stmt.Call.Fun.(*ast.FuncLit); isAnon {
				// Check if WaitGroup is used in the enclosing function or inside the goroutine
				if !hasWaitGroup && !bodyUsesWaitGroup(stmt.Call.Fun.(*ast.FuncLit).Body) {
					addFinding(RuleR03, stmt.Pos(), "unowned go func spawned without WaitGroup or errgroup")
				}
			} else if !hasWaitGroup {
				addFinding(RuleR03, stmt.Pos(), "unowned goroutine spawned without WaitGroup or errgroup")
			}
		case *ast.CallExpr:
			if isHandler && (isPkgCall(stmt.Fun, "context", "Background") || isPkgCall(stmt.Fun, "context", "TODO")) {
				addFinding(RuleR05, stmt.Pos(), "context.Background() or context.TODO() used inside HTTP handler; use r.Context()")
			}
		}
		return true
	}

	for _, s := range body.List {
		ast.Inspect(s, walkStmts)
	}
}

func isHTTPHandlerSignature(fnType *ast.FuncType) bool {
	if fnType == nil || fnType.Params == nil {
		return false
	}
	hasReq := false
	hasResp := false
	for _, field := range fnType.Params.List {
		if isStarSelector(field.Type, "http", "Request") {
			hasReq = true
		}
		if isSelectorType(field.Type, "http", "ResponseWriter") {
			hasResp = true
		}
		// Also support popular context wrappers like gin/echo/fiber or custom handler taking *http.Request
	}
	return hasReq && hasResp
}

func paramsHaveWaitGroup(fnType *ast.FuncType) bool {
	if fnType == nil || fnType.Params == nil {
		return false
	}
	for _, field := range fnType.Params.List {
		if isStarSelector(field.Type, "sync", "WaitGroup") || isSelectorType(field.Type, "sync", "WaitGroup") {
			return true
		}
	}
	return false
}

func bodyUsesWaitGroup(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if x.Sel.Name == "Add" || x.Sel.Name == "Done" || x.Sel.Name == "Wait" {
				found = true
			}
			if isSelectorIdent(x, "sync", "WaitGroup") {
				found = true
			}
		}
		return true
	})
	return found
}

func isSelectorType(expr ast.Expr, pkg, name string) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	return isSelectorIdent(expr, pkg, name)
}

func isStarSelector(expr ast.Expr, pkg, name string) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	return isSelectorIdent(star.X, pkg, name)
}

func isSelectorIdent(expr ast.Expr, pkg, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return id.Name == pkg && sel.Sel.Name == name
}

func isPkgCall(fun ast.Expr, pkg, name string) bool {
	return isSelectorIdent(fun, pkg, name)
}

func isMethodCall(fun ast.Expr, method string) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if id, ok := sel.X.(*ast.Ident); ok && id.Name == "http" {
		return false
	}
	return sel.Sel.Name == method
}

func isZeroLiteral(expr ast.Expr) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok {
		return false
	}
	return lit.Value == "0"
}

// RunCLI executes the command-line interface with given args and streams, returning the exit code (0, 1, or 2).
func RunCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	sub := args[0]
	if sub == "-h" || sub == "--help" || sub == "help" {
		printUsage(stdout)
		return 0
	}
	if sub != "check" {
		fmt.Fprintf(stderr, "error: unknown command %q (expected 'check')\n", sub)
		printUsage(stderr)
		return 2
	}

	format := "json"
	minSev := SeverityLow
	var rulesFlag []string
	var positional []string

	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "-h" || arg == "--help":
			printUsage(stdout)
			return 0
		case arg == "--format":
			if i+1 >= len(rest) {
				fmt.Fprintln(stderr, "error: --format requires a value (json|md)")
				return 2
			}
			i++
			format = rest[i]
		case strings.HasPrefix(arg, "--format="):
			format = strings.TrimPrefix(arg, "--format=")
		case arg == "--min-severity":
			if i+1 >= len(rest) {
				fmt.Fprintln(stderr, "error: --min-severity requires a value (low|med|high)")
				return 2
			}
			i++
			minSev = Severity(rest[i])
		case strings.HasPrefix(arg, "--min-severity="):
			minSev = Severity(strings.TrimPrefix(arg, "--min-severity="))
		case arg == "--rules":
			if i+1 >= len(rest) {
				fmt.Fprintln(stderr, "error: --rules requires a comma-separated list of rule IDs")
				return 2
			}
			i++
			rulesFlag = append(rulesFlag, rest[i])
		case strings.HasPrefix(arg, "--rules="):
			rulesFlag = append(rulesFlag, strings.TrimPrefix(arg, "--rules="))
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "error: unknown flag %q\n", arg)
			return 2
		default:
			positional = append(positional, arg)
		}
	}

	if format != "json" && format != "md" {
		fmt.Fprintf(stderr, "error: invalid format %q (expected json or md)\n", format)
		return 2
	}

	if len(positional) != 1 {
		fmt.Fprintln(stderr, "error: check requires exactly one <path> argument")
		printUsage(stderr)
		return 2
	}

	rep, err := CheckPath(positional[0], Options{
		MinSeverity: minSev,
		Rules:       rulesFlag,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	if format == "json" {
		if err := FormatJSON(stdout, rep); err != nil {
			fmt.Fprintf(stderr, "error writing json: %v\n", err)
			return 2
		}
	} else {
		if err := FormatMarkdown(stdout, rep); err != nil {
			fmt.Fprintf(stderr, "error writing markdown: %v\n", err)
			return 2
		}
	}

	if len(rep.Findings) > 0 {
		return 1
	}
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: go-service-patterns check <path> [--format json|md] [--min-severity low|med|high] [--rules SK033-R01,...]")
}
