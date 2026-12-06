# Operations

- Service desk fields: number, sys_id, assignment_group, short_description, description, parent_incident, problem_id, correlation_id, opened_at, work_notes and attachment metadata.
- Only a confirmed terminal event and a consistent ledger support success; absence of logs is inconclusive.
- Retry is not authorized by the lab. Propose, never execute remediation or close tickets.
- Customer response: status, confirmed facts, next step; no raw log, code, secrets or internal ownership speculation.
- Technical handoff: evidence IDs and verified boundary, not blame.
- Current source may not match deployed artifact; inspect deployed commit before interpreting behavior.
