# Lens: security and PII

This lens has a lower bar than the others: a real exposure counts even when it's unlikely to be exploited. It still has to be reachable (see `reviewer.md`). Finding IDs: `security-<k>`.

- **Injection.** SQL built by joining strings instead of parameters, shell commands built from input, and untrusted input in templates, headers or redirects.
- **Auth gaps.** Endpoints or handlers without authentication. One user reading or changing another's data: a customer's order, a restaurant's menu, a courier's jobs.
- **Secrets.** Keys, tokens, passwords or connection strings in code, config, tests, fixtures, logs or error messages. Committed `.env` files.
- **PII.** Names, addresses, phone numbers, emails, payment details and courier location must not appear in logs, error messages, metric labels or traces, or in responses to callers who don't need them.
- **Boundary input.** Untrusted input used without validation where it enters (HTTP, external APIs, queue messages, config).
- **Supply chain.** A new dependency that isn't needed or isn't pinned. GitHub Actions not pinned to a commit SHA (ADR-0001).

A secret or PII exposure is a blocker. Set every other finding's level by its harm (`reviewer.md`).
