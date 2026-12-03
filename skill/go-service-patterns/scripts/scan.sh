#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
  echo "usage: scan.sh <path>" >&2
  exit 2
fi

target="$1"
if [ ! -e "$target" ]; then
  echo "error: path does not exist: $target" >&2
  exit 2
fi

if [ -f "$target" ]; then
  case "$target" in
    *.go) files="$target" ;;
    *) echo "error: target file must be a .go file" >&2; exit 2 ;;
  esac
else
  files=$(find "$target" -type f -name '*.go' ! -name '*_test.go' ! -path '*/vendor/*' ! -path '*/.*' | LC_ALL=C sort)
fi

if [ -z "$files" ]; then
  exit 0
fi

found=0
for file in $files; do
  out=$(awk -f "$(dirname "$0")/ rules.awk" "$file" 2>/dev/null || true)
  if [ -z "$out" ]; then
    out=$(awk '
      BEGIN {
        has_srv_start = 0; srv_line = 0;
        has_sig = 0; has_shutdown = 0;
        has_eg_ctx = 0; eg_line = 0;
        has_wg = 0; in_handler = 0;
      }
      /signal\.NotifyContext|signal\.Notify/ { has_sig = 1 }
      /\.Shutdown\(/ { has_shutdown = 1 }
      /errgroup\.WithContext/ { has_eg_ctx = 1 }
      /sync\.WaitGroup|\.Add\(|\.Done\(|\.Wait\(/ { has_wg = 1 }
      /func .*http\.ResponseWriter.*\*http\.Request/ { in_handler = 1 }
      /^}/ { in_handler = 0 }
      /http\.ListenAndServe\(|http\.ListenAndServeTLS\(/ {
        printf "%s:%d: SK033-R01 http.ListenAndServe used without http.Server timeouts\n", FILENAME, FNR
        if (has_srv_start == 0) { has_srv_start = 1; srv_line = FNR }
      }
      /\.ListenAndServe\(|\.ListenAndServeTLS\(/ {
        if (has_srv_start == 0) { has_srv_start = 1; srv_line = FNR }
      }
      /&http\.Server\{/ {
        srv_open = FNR; has_rht = 0; has_idle = 0; in_srv = 1
      }
      in_srv && /ReadHeaderTimeout:|ReadTimeout:/ { has_rht = 1 }
      in_srv && /IdleTimeout:/ { has_idle = 1 }
      in_srv && /}/ {
        if (!has_rht || !has_idle) {
          printf "%s:%d: SK033-R01 http.Server missing ReadHeaderTimeout or IdleTimeout\n", FILENAME, srv_open
        }
        in_srv = 0
      }
      /http\.DefaultClient|http\.(Get|Post|PostForm|Head)\(|&http\.Client\{\}/ {
        printf "%s:%d: SK033-R02 http.Client missing Timeout or use of http.DefaultClient\n", FILENAME, FNR
      }
      /go func\(/ {
        gofunc_lines[++gofunc_count] = FNR
      }
      in_handler && /context\.(Background|TODO)\(\)/ {
        printf "%s:%d: SK033-R05 context.Background() or context.TODO() inside HTTP handler\n", FILENAME, FNR
      }
      /log\.(Print|Fatal|Panic)|fmt\.Print(f|ln)?\(/ {
        printf "%s:%d: SK033-R06 unstructured log/fmt call instead of log/slog\n", FILENAME, FNR
      }
      /var [a-zA-Z0-9_]+ errgroup\.Group|&errgroup\.Group\{/ {
        if (eg_line == 0) { eg_line = FNR }
      }
      END {
        if (!has_wg) {
          for (i = 1; i <= gofunc_count; i++) {
            printf "%s:%d: SK033-R03 go func without WaitGroup or errgroup\n", FILENAME, gofunc_lines[i]
          }
        }
        if (has_srv_start && (!has_sig || !has_shutdown)) {
          printf "%s:%d: SK033-R04 server started without signal.NotifyContext and Shutdown\n", FILENAME, srv_line
        }
        if (eg_line > 0 && !has_eg_ctx) {
          printf "%s:%d: SK033-R07 errgroup.Group used without errgroup.WithContext\n", FILENAME, eg_line
        }
      }
    ' "$file")
  fi
  if [ -n "$out" ]; then
    printf "%s\n" "$out"
    found=1
  fi
done

if [ "$found" -eq 1 ]; then
  exit 1
fi
exit 0
