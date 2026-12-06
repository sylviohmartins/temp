#!/usr/bin/env sh
set -eu

for script in .gitlab/ci/scripts/*.sh scripts/*.sh; do
  case "$(head -n 1 "$script")" in
    *bash*) bash -n "$script" ;;
    *) sh -n "$script" ;;
  esac
done
python3 -m py_compile .gitlab/ci/scripts/*.py
python3 .gitlab/ci/scripts/check-ci.py
python3 .gitlab/ci/scripts/check-flows.py
python3 .gitlab/ci/scripts/check-tasks.py
python3 -m unittest discover -s .gitlab/ci/scripts -p 'test_*.py' -v
