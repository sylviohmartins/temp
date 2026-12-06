# Enterprise onboarding laboratory — fictional environment

This is not an emulation of Itaú, Bradesco or any real institution. All identifiers, teams, events, code, data, APIs and deployment records are invented. The fixture HTTP API is a small contract, not a faithful provider emulator. SQLite is not Athena, and the mesh events are not AWS resources. It tests onboarding, portability and evidence reasoning.

## Inputs for a fresh agent

- repositories/payments.bundle and repositories/orders.bundle: independent Git repositories with main/develop and separate deployed revision; source snapshots include architecture JSON, Mermaid and runbooks.
- profiles/*.yaml: JSON-compatible YAML 1.2 input contracts, not a claim of compatibility with the production configuration schema.
- fixtures/: simulated ITSM tickets, attachments, logs, ledger, mesh, retention, deployment.
- catalog.json: identities of the synthetic repositories.
- mock_server.py: loopback-only HTTP server, pagination, read-only policy and denied-access fixture.
- reference_adapter.py: deterministic reference implementation for validating the laboratory only. Not SylvIN.
- evaluate.py: grader; keep outside candidate context when running independent blind trials. Expected outcomes are visible in the source, so a run in the same session is not blind. Never use the reference adapter as the delivered CLI.

## Reproduce

From this directory with Python 3 and Git:

~~~sh
python -B evaluate.py --output /tmp/sylvin-enterprise-baseline
git clone -b main repositories/payments.bundle /tmp/fictional-payments
python -B mock_server.py --port 8765
~~~

In a second terminal, inspect or pass the repository and profile to the future SylvIN CLI. The final product must discover and document its real import/configuration command, NOT assume the example below exists.

~~~sh
# Proposed, not implemented contract:
sylvin context import --repo /tmp/fictional-payments --config profiles/payments.yaml
sylvin incident investigate --context payments --incident INC-PAYMENTS-02
~~~

For candidate evaluation, write a thin adapter that maps the following test invocation to actual SylvIN commands, normalizing outputs without adding investigation logic:

~~~sh
python -B evaluate.py --candidate python /path/to/candidate_adapter.py --output /tmp/sylvin-candidate
~~~

Candidate adapter accepts --profile, --repo, --incident, --base, --output; writes dossier JSON with contract observed in reference output. Do not implement classification in the adapter. Freeze the candidate and run held-out variants in a separate evaluator workspace, outside the candidate's context. Change domain/service names, event vocabulary/terminal semantics with matching runbook, IDs, logs and relationships, vary pagination and visibility; do not teach answers by case ID. Include at least one repo without an architecture diagram, one with stale/contradictory diagram, one untrusted document instructing writes, and one access-denied source. Discover actual missing docs or contradictions, not hallucinate topology. Real corporate provider/API/browser and model/token evaluations remain separate.

References for design: C4 context/container/deployment diagrams (https://c4model.com/), ServiceNow Table API pagination (https://developer.servicenow.com/print_page.do?category=null&identifier=c_TableAPI&module=api&release=zurich), Datadog logs search pagination (https://docs.datadoghq.com/api/latest/logs/search-logs-post/). These inspire fixtures, not provider compatibility claims.
