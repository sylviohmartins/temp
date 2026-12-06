#!/usr/bin/env sh
# Funções compartilhadas pela análise e pelo gate de qualidade.
# Os caminhos são relativos à raiz do módulo, como nas demais tarefas Mise.
lint_dir=reports/quality/lint

prepare_lint_reports() {
  for dir in reports reports/quality "$lint_dir"; do
    if [ -L "$dir" ]; then
      printf 'Diretório de relatórios não pode ser um link: %s\n' "$dir" >&2
      return 1
    fi
    mkdir -p "$dir" || return
  done
  # Remove somente os artefatos conhecidos, preservando diagnósticos históricos.
  rm -f "$lint_dir/lint.json" "$lint_dir/lint.txt" "$lint_dir/lint.stderr.txt" \
    "$lint_dir/lint.html" "$lint_dir/gl-code-quality-report.json" "$lint_dir/status.txt" || return
}

write_lint_state() {
  # O status é o manifesto da execução atual, não um resultado inferido do HTML.
  printf 'state=%s\nstage=%s\nexit_code=%s\nanalysis_exit=%s\nreport_exit=%s\n' \
    "$1" "$2" "$3" "$4" "$5" > "$lint_dir/status.txt"
}
