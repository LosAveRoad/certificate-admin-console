# Certificate Admin Console

Internal admin console for a multi-tenant training platform.

## Quick Start

<!-- One documented command to install/use declared dependencies, initialize demo data, and start the complete app -->

```bash
# TODO: add one-command startup
```

## Verification

<!-- Optional second command to run automated verification -->

```bash
# TODO: add verification command
```

## Actor Context (Headers / Tokens)

<!-- Document seeded tenant admins (alice@east.test, bob@west.test) and the header/token used to identify the actor -->

| Tenant | Timezone | Admin | Actor Header / Token |
| --- | --- | --- | --- |
| East | `Australia/Sydney` | `alice@east.test` | `TODO` |
| West | `Australia/Perth` | `bob@west.test` | `TODO` |

## Demo Data & 100,000-Row Generation

- Default quick-start dataset: TODO
- Generate 100,000 certificate rows for one tenant (without altering the default quick-start dataset):

```bash
# TODO: add 100k generation command
```

## Acceptance Scenarios (A1–A7) Reproduction Steps

### A1. Tenant isolation
- TODO

### A2. Retry safety
- TODO

### A3. Key misuse
- TODO

### A4. Learner outcomes
- TODO

### A5. DST and local date
- TODO

### A6. Export growth (100,000 rows)
- TODO

### A7. Revocation audit
- TODO

## Known Defects & Unfinished Work

- None documented yet.

## Submission Artifacts

- AI session exports: `ai/sessions/`
- AI session index: `ai/session-index.csv`
- Decision log: `ai/decision-log.md`
- Completeness declaration: `ai/completeness-declaration.md`
- Written technical answers (no AI assistance): `written-answers.md`
