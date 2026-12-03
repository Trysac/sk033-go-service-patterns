# Security & Threat Model

## Threat Model

`go-service-patterns` performs local static analysis on Go source repositories. It is designed to be safe for use in automated agent environments.

### Defended

1. **Arbitrary Code Execution**: Code is parsed using `go/parser` and `go/ast`. It is never executed, compiled, or loaded as a plugin.
2. **Resource Exhaustion**: Analysis is constrained by `MaxFileSize` (2 MiB) and `MaxFiles` (10,000) limits to prevent crashes on large repositories.
3. **Data Exfiltration**: The tool operates entirely offline. It contains no networking code and does not read environment variables.

### Not Defended

1. **Malicious Syntax**: While the tool handles syntax errors gracefully (exit code 2), intentionally crafted malicious source files intended to exploit vulnerabilities in the Go standard library parser are out of scope.
2. **Local File Access**: The tool will read any file path accessible to the user running the CLI, including sensitive files if explicitly targeted by the user.