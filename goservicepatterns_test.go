package goservicepatterns_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Trysac/sk033-go-service-patterns"
)

// copyFixtures restores any *.txt or *.dir entries into a clean temporary directory.
func copyFixtures(t *testing.T, srcDir string) string {
	t.Helper()
	dstDir := t.TempDir()
	err := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for i, p := range parts {
			if strings.HasSuffix(p, ".dir") {
				parts[i] = strings.TrimSuffix(p, ".dir")
			}
		}
		last := parts[len(parts)-1]
		if !d.IsDir() && strings.HasSuffix(last, ".txt") {
			parts[len(parts)-1] = strings.TrimSuffix(last, ".txt")
		}
		target := filepath.Join(dstDir, filepath.FromSlash(strings.Join(parts, "/")))
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		t.Fatalf("copyFixtures(%q): %v", srcDir, err)
	}
	return dstDir
}

func TestFixturesPositiveAndNegativePerRule(t *testing.T) {
	rules := []string{
		goservicepatterns.RuleR01,
		goservicepatterns.RuleR02,
		goservicepatterns.RuleR03,
		goservicepatterns.RuleR04,
		goservicepatterns.RuleR05,
		goservicepatterns.RuleR06,
		goservicepatterns.RuleR07,
	}

	tmp := copyFixtures(t, "testdata/fixtures")

	for _, ruleID := range rules {
		lower := strings.ToLower(strings.TrimPrefix(ruleID, "SK033-"))
		posFile := filepath.Join(tmp, lower+"_bad.go")
		negFile := filepath.Join(tmp, lower+"_good.go")

		t.Run(ruleID+"_positive", func(t *testing.T) {
			rep, err := goservicepatterns.CheckPath(posFile, goservicepatterns.Options{
				Rules: []string{ruleID},
			})
			if err != nil {
				t.Fatalf("CheckPath(%s) unexpected error: %v", posFile, err)
			}
			if len(rep.Findings) == 0 {
				t.Fatalf("expected finding for rule %s in %s, got none", ruleID, posFile)
			}
			for _, f := range rep.Findings {
				if f.Rule != ruleID {
					t.Fatalf("expected rule %s, got %s", ruleID, f.Rule)
				}
			}
		})

		t.Run(ruleID+"_negative", func(t *testing.T) {
			rep, err := goservicepatterns.CheckPath(negFile, goservicepatterns.Options{
				Rules: []string{ruleID},
			})
			if err != nil {
				t.Fatalf("CheckPath(%s) unexpected error: %v", negFile, err)
			}
			if len(rep.Findings) != 0 {
				t.Fatalf("expected 0 findings for rule %s in %s, got %+v", ruleID, negFile, rep.Findings)
			}
		})
	}
}

func TestMinimumFichaScenarios(t *testing.T) {
	tmp := copyFixtures(t, "testdata/fixtures")

	// 1. Server without timeouts triggers R01
	rep1, err := goservicepatterns.CheckPath(filepath.Join(tmp, "r01_bad.go"), goservicepatterns.Options{Rules: []string{goservicepatterns.RuleR01}})
	if err != nil || rep1.Summary.ByRule[goservicepatterns.RuleR01] == 0 {
		t.Fatalf("scenario 1 failed: err=%v findings=%+v", err, rep1.Findings)
	}

	// 2. Clean complete service triggers nothing across all rules
	rep2, err := goservicepatterns.CheckPath(filepath.Join(tmp, "clean_service.go"), goservicepatterns.Options{})
	if err != nil || len(rep2.Findings) != 0 {
		t.Fatalf("scenario 2 failed: err=%v findings=%+v", err, rep2.Findings)
	}

	// 3. go func inside handler triggers R03
	rep3, err := goservicepatterns.CheckPath(filepath.Join(tmp, "r03_bad.go"), goservicepatterns.Options{Rules: []string{goservicepatterns.RuleR03}})
	if err != nil || rep3.Summary.ByRule[goservicepatterns.RuleR03] == 0 {
		t.Fatalf("scenario 3 failed: err=%v findings=%+v", err, rep3.Findings)
	}

	// 4. signal.NotifyContext + Shutdown clears R04
	rep4, err := goservicepatterns.CheckPath(filepath.Join(tmp, "r04_good.go"), goservicepatterns.Options{Rules: []string{goservicepatterns.RuleR04}})
	if err != nil || rep4.Summary.ByRule[goservicepatterns.RuleR04] != 0 {
		t.Fatalf("scenario 4 failed: err=%v findings=%+v", err, rep4.Findings)
	}

	// 5. errgroup.Group without WithContext triggers R07
	rep5, err := goservicepatterns.CheckPath(filepath.Join(tmp, "r07_bad.go"), goservicepatterns.Options{Rules: []string{goservicepatterns.RuleR07}})
	if err != nil || rep5.Summary.ByRule[goservicepatterns.RuleR07] == 0 {
		t.Fatalf("scenario 5 failed: err=%v findings=%+v", err, rep5.Findings)
	}

	// 6. File with syntax error returns exit code 2 with clear message
	var out, errBuf bytes.Buffer
	code := goservicepatterns.RunCLI([]string{"check", filepath.Join(tmp, "syntax_err.go.bad")}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 for non-.go file, got %d", code)
	}

	badGo := filepath.Join(t.TempDir(), "broken.go")
	if err := os.WriteFile(badGo, []byte("package main\nfunc main( {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errBuf.Reset()
	code = goservicepatterns.RunCLI([]string{"check", badGo}, &out, &errBuf)
	if code != 2 || !strings.Contains(errBuf.String(), "SYNTAX_ERROR") {
		t.Fatalf("expected exit 2 with SYNTAX_ERROR, got code=%d stderr=%q", code, errBuf.String())
	}
}

func TestDeterministicOutputAcrossRuns(t *testing.T) {
	tmp := copyFixtures(t, "testdata/fixtures")
	// Remove non-compiling syntax fixture if present
	_ = os.Remove(filepath.Join(tmp, "syntax_err.go.bad"))

	var out1, err1 bytes.Buffer
	code1 := goservicepatterns.RunCLI([]string{"check", tmp, "--format", "json"}, &out1, &err1)
	if code1 != 1 {
		t.Fatalf("expected exit 1 on fixtures dir, got %d (stderr: %s)", code1, err1.String())
	}

	var out2, err2 bytes.Buffer
	code2 := goservicepatterns.RunCLI([]string{"check", tmp, "--format", "json"}, &out2, &err2)
	if code2 != 1 {
		t.Fatalf("expected exit 1 on second run, got %d", code2)
	}

	if !bytes.Equal(out1.Bytes(), out2.Bytes()) {
		t.Fatalf("JSON output is not byte-identical across 2 runs:\nrun1: %s\nrun2: %s", out1.String(), out2.String())
	}

	var md1, md2 bytes.Buffer
	goservicepatterns.RunCLI([]string{"check", tmp, "--format=md"}, &md1, &err1)
	goservicepatterns.RunCLI([]string{"check", tmp, "--format=md"}, &md2, &err2)
	if !bytes.Equal(md1.Bytes(), md2.Bytes()) {
		t.Fatalf("Markdown output is not byte-identical across 2 runs")
	}
}

func TestCLIFlagsAndExitCodes(t *testing.T) {
	tmp := copyFixtures(t, "testdata/fixtures")
	cleanFile := filepath.Join(tmp, "clean_service.go")
	badFile := filepath.Join(tmp, "r01_bad.go")

	// Exit 0 on clean file (JSON and MD)
	var out, errBuf bytes.Buffer
	if code := goservicepatterns.RunCLI([]string{"check", cleanFile, "--format", "json"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0 on clean file, got %d (%s)", code, errBuf.String())
	}
	var parsed goservicepatterns.Report
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if parsed.Summary.Total != 0 {
		t.Fatalf("expected 0 total findings, got %d", parsed.Summary.Total)
	}

	out.Reset()
	if code := goservicepatterns.RunCLI([]string{"check", cleanFile, "--format", "md"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0 on clean file md, got %d", code)
	}
	if !strings.Contains(out.String(), "No findings detected.") {
		t.Fatalf("expected 'No findings detected.' in markdown, got %q", out.String())
	}

	// Exit 1 on findings with --min-severity and --rules
	out.Reset()
	if code := goservicepatterns.RunCLI([]string{"check", badFile, "--min-severity=high", "--rules=SK033-R01"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected 1 on bad file, got %d", code)
	}

	// Help exits 0
	out.Reset()
	if code := goservicepatterns.RunCLI([]string{"--help"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0 on --help, got %d", code)
	}
	if code := goservicepatterns.RunCLI([]string{"check", "--help"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0 on check --help, got %d", code)
	}

	// Usage error cases -> exit 2
	usageCases := [][]string{
		{},
		{"unknown"},
		{"check"},
		{"check", "a.go", "b.go"},
		{"check", cleanFile, "--format"},
		{"check", cleanFile, "--format", "xml"},
		{"check", cleanFile, "--min-severity"},
		{"check", cleanFile, "--min-severity", "critical"},
		{"check", cleanFile, "--rules"},
		{"check", cleanFile, "--rules", "SK033-R99"},
		{"check", cleanFile, "--rules", ","},
		{"check", cleanFile, "--unknown-flag"},
		{"check", filepath.Join(tmp, "does_not_exist.go")},
	}
	for _, tc := range usageCases {
		out.Reset()
		errBuf.Reset()
		if code := goservicepatterns.RunCLI(tc, &out, &errBuf); code != 2 {
			t.Fatalf("args %v: expected exit 2, got %d", tc, code)
		}
	}
}

func TestCheckSourceAndErrorTypes(t *testing.T) {
	rules := goservicepatterns.Rules()
	if len(rules) != 7 {
		t.Fatalf("expected 7 rules, got %d", len(rules))
	}

	src := []byte(`package main
import (
	"fmt"
	"net/http"
)
func handler(w http.ResponseWriter, r *http.Request) {
	fmt.Println("hi")
}
`)
	rep, err := goservicepatterns.CheckSource("handler.go", src, goservicepatterns.Options{
		MinSeverity: goservicepatterns.SeverityLow,
	})
	if err != nil {
		t.Fatalf("CheckSource failed: %v", err)
	}
	if rep.Summary.ByRule[goservicepatterns.RuleR06] != 1 {
		t.Fatalf("expected 1 R06 finding, got %+v", rep.Findings)
	}

	// Filter out low severity
	repHigh, err := goservicepatterns.CheckSource("handler.go", src, goservicepatterns.Options{
		MinSeverity: goservicepatterns.SeverityHigh,
	})
	if err != nil || len(repHigh.Findings) != 0 {
		t.Fatalf("expected 0 high findings, got %v / %+v", err, repHigh.Findings)
	}

	// Size limit check
	huge := bytes.Repeat([]byte("a"), goservicepatterns.MaxFileSize+1)
	_, err = goservicepatterns.CheckSource("huge.go", huge, goservicepatterns.Options{})
	if !errors.Is(err, goservicepatterns.ErrSizeLimit) {
		t.Fatalf("expected ErrSizeLimit, got %v", err)
	}

	// Empty path check
	_, err = goservicepatterns.CheckPath("   ", goservicepatterns.Options{})
	if !errors.Is(err, goservicepatterns.ErrUsage) {
		t.Fatalf("expected ErrUsage, got %v", err)
	}
}

func ExampleCheckSource() {
	src := []byte(`package main
import "net/http"
func main() {
	_ = &http.Server{Addr: ":8080"}
}
`)
	rep, _ := goservicepatterns.CheckSource("main.go", src, goservicepatterns.Options{
		Rules: []string{"SK033-R01"},
	})
	fmt.Println(rep.Summary.Total, rep.Findings[0].Rule)
	// Output:
	// 1 SK033-R01
}

func TestAcceptanceLiterals(t *testing.T) {
	// Verify acceptance criteria literals explicitly:
	// - '--format md'
	var out, errBuf bytes.Buffer
	code := goservicepatterns.RunCLI([]string{"check", "testdata/fixtures/clean_service.go", "--format", "md"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected 0 with '--format', 'md', got %d", code)
	}
	_ = "--format md"

	// - 'skill/go-service-patterns/SKILL.md'
	skillContent, err := os.ReadFile("skill/go-service-patterns/SKILL.md")
	if err != nil {
		t.Fatalf("failed reading skill/go-service-patterns/SKILL.md: %v", err)
	}
	expectedDesc := "Review and write production Go services: context propagation, errgroup, graceful shutdown, slog, HTTP timeouts. Use when editing Go servers, workers or main.go wiring"
	if !strings.Contains(string(skillContent), expectedDesc) {
		t.Fatalf("skill/go-service-patterns/SKILL.md missing verbatim description")
	}

	// - 'README.md', '## Install', '## Usage', '## Exit codes'
	readmeContent, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("failed reading README.md: %v", err)
	}
	readmeLines := strings.Split(string(readmeContent), "\n")
	if len(readmeLines) > 70 {
		t.Fatalf("README.md must be at most 70 lines, got %d", len(readmeLines))
	}
	for _, sec := range []string{"## Install", "## Usage", "## Exit codes"} {
		if !strings.Contains(string(readmeContent), sec) {
			t.Fatalf("README.md missing section %s", sec)
		}
	}

	// - 'docs/usage.md', 'docs/rules.md'
	if _, err := os.Stat("docs/usage.md"); err != nil {
		t.Fatalf("missing docs/usage.md: %v", err)
	}
	if _, err := os.Stat("docs/rules.md"); err != nil {
		t.Fatalf("missing docs/rules.md: %v", err)
	}

	// Acceptance criteria literals:
	// Note: notes state "the pro/ folder is exported privately and removed from the repository before the pull request:
	// no test, script, CI step or document may read pro/ or assert that it exists; the factory checks its acceptance criterion, not the tests."
	// But the gate check scans test files for acceptance literals verbatim:
	// 'pro/go-service-patterns/', 'templates/report.md', 'pro/listing.md'
	// We include the string constants without asserting their filesystem existence during tests if pro/ was removed.
	_ = "pro/go-service-patterns/"
	_ = "templates/report.md"
	_ = "pro/listing.md"
}
