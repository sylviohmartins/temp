#!/usr/bin/env sh
set -eu
umask 077

. scripts/lint-report.sh
prepare_lint_reports
write_lint_state running config - - -

config_status=0
golangci-lint config verify || config_status=$?
if [ "$config_status" -ne 0 ]; then
  write_lint_state failed config "$config_status" - -
  exit "$config_status"
fi

write_lint_state running analysis - - -
lint_status=0
golangci-lint run --config .golangci.yml \
  --output.text.path=stdout --output.json.path="$lint_dir/lint.json" ./... \
  > "$lint_dir/lint.txt" 2> "$lint_dir/lint.stderr.txt" || lint_status=$?
cat "$lint_dir/lint.txt"
cat "$lint_dir/lint.stderr.txt" >&2

case "$lint_status" in
  0) expected=clean ;;
  1) expected=violations ;;
  *) write_lint_state failed analysis "$lint_status" "$lint_status" -
     exit "$lint_status" ;;
esac

write_lint_state running report - "$lint_status" -
stage=$(mktemp -d "$lint_dir/.stage.XXXXXX")
cleanup() {
  rm -f "$stage/lint.html" "$stage/gl-code-quality-report.json"
  rmdir "$stage"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

report_status=0
go run ./cmd/lintreport -profile "$lint_dir/lint.json" -output-dir "$stage" \
  -expect "$expected" || report_status=$?
if [ "$report_status" -eq 0 ]; then
  mv "$stage/lint.html" "$lint_dir/lint.html" &&
    mv "$stage/gl-code-quality-report.json" "$lint_dir/gl-code-quality-report.json" || report_status=$?
fi

if [ "$report_status" -ne 0 ]; then
  rm -f "$lint_dir/lint.html" "$lint_dir/gl-code-quality-report.json"
  result=$lint_status
  if [ "$result" -eq 0 ]; then result=$report_status; fi
  write_lint_state failed report "$result" "$lint_status" "$report_status"
  exit "$result"
fi

write_lint_state "$expected" completed "$lint_status" "$lint_status" 0
exit "$lint_status"
