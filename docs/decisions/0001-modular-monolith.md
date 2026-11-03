# 0001: Modular monolith for the backend

- **Status:** Accepted
- **Date:** 2026-11-03

## Context

The project needs customer, visit, revenue, and later prediction features while staying understandable and small enough for step-by-step development.

## Decision

Keep one Go API application and organize backend code by feature under `backend/internal/`. `backend/cmd/api` starts the application and wires shared infrastructure. A feature may use handler, service, and repository layers when needed; do not create unused layers or generic cross-feature packages preemptively. Python analytics may run as a separate service when predictions are introduced.

## Consequences

- Features remain grouped and can evolve without scattering their code across global layer folders.
- Shared infrastructure such as PostgreSQL lives under `internal/platform/`.
- New services are not introduced until a concrete need justifies them.
