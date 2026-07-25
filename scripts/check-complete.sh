#!/usr/bin/env bash
set -euo pipefail

PLAN_DIR="${1:-.planning/2026-07-25-ironing}"
TASK_PLAN="$PLAN_DIR/task_plan.md"

if [ ! -f "$TASK_PLAN" ]; then
  echo "ERROR: No task_plan.md found at $TASK_PLAN"
  exit 1
fi

ALL_COMPLETE=true
PHASE=0
while IFS= read -r line; do
  if echo "$line" | grep -qE '^### Phase'; then
    PHASE=$((PHASE + 1))
  fi
  if echo "$line" | grep -qE '^\*\*Status:\*\*'; then
    STATUS=$(echo "$line" | sed 's/.*\*\*Status:\*\*\s*//')
    if [ "$STATUS" != "complete" ]; then
      ALL_COMPLETE=false
      echo "Phase $PHASE: $STATUS (not complete)"
    fi
  fi
done < "$TASK_PLAN"

if [ "$ALL_COMPLETE" = true ]; then
  echo "ALL PHASES COMPLETE"
  exit 0
else
  echo "Some phases still pending"
  exit 1
fi
