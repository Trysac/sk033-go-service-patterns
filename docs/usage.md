# CLI and Library Usage

## Command Line Interface

```bash
go-service-patterns check <path> [--format json|md] [--min-severity low|med|high] [--rules SK033-R01,...]
```

### Flags

- `<path>`: Path to a `.go` file or directory containing Go source files. Hidden directories, `vendor/`, `testdata/`, and `*_test.go` files are skipped during directory walks.
- `--format json|md`: Output format. Defaults to `json`. Both formats produce deterministic, byte-identical output across runs on the same input.
- `--min-severity low|med|high`: Minimum severity threshold to include in the report. Defaults to `low`.
- `--rules SK033-R01,...`: Comma-separated list of rule IDs to evaluate. Defaults to all rules (`SK033-R01` through `SK033-R07`).
- `-h`, `--help`: Print usage instructions and exit `0`.

### Exit Codes

- `0`: Clean scan — no findings matched the active rules and minimum severity.
- `1`: Findings detected — one or more issues matched.
- `2`: Usage or parse error — invalid flag, unknown rule ID, missing path, file size limit exceeded, or Go syntax error.

## Lite Shell Scanner

When working without compiling the Go CLI, run the POSIX shell scanner included in the skill folder:

```bash
sh skill/go-service-patterns/scripts/scan.sh <path>
```

It prints findings as `file:line: RULE message` and uses the same exit codes (`0`, `1`, `2`).
