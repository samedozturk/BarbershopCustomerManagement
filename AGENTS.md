# Project guidance

- Before changing code, read `README.md` and the relevant files under `docs/decisions/`.
- Keep the backend a modular monolith. Put feature code in its own `backend/internal/<feature>` package; keep `cmd/api` for startup and wiring.
- Add layers only when a feature needs them. Avoid generic `utils` or `common` packages and speculative empty modules.
- Scope all business-owned data and queries to the authenticated business. Never trust a client-supplied `business_id` without checking membership.
- Put credentials and local configuration in `.env`; never commit `.env`, customer data, or biometric data.
- Keep database changes in new, ordered migration files. Do not edit a migration after it has been applied.
- Add focused tests for critical behavior, especially authentication, tenant isolation, join-request decisions, and revenue calculations.
- Update the local Postman collection in `postman/` whenever an API endpoint is added or changed; keep `postman/` out of Git.
- Keep `reports/` local and out of Git; keep technical decisions in `docs/decisions/` and update the README when the current project structure or run instructions change.
