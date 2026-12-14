# Security & Privacy Policy

PsyNote is a privacy-by-design clinical documentation assistant for psychiatrists. Because it supports healthcare workflows, preventing personally identifiable information (PII) leakage is a core architectural invariant.

## Privacy-by-Design Guarantees

- **5-Stage Fail-Closed PII Gate (Go):** All clinical text passes through an in-process Go anonymizer (`services/gateway/internal/anonymizer/`) before leaving the local perimeter. If the validation gate detects residual PII, processing fails closed instead of forwarding text to an external LLM.
- **Local Embeddings:** Vector embeddings (`multilingual-e5-large`) are computed locally inside the `rag` service; raw clinical records are never sent to external embedding APIs.
- **Zero-PII Persistence:** PostgreSQL stores users, sessions, metadata, and anonymized generation history. Qdrant stores only anonymized text chunks.
- **Authentication:** Passwords are hashed with Argon2id (OWASP defaults: 64 MiB memory, 3 iterations, parallelism 2) and sessions use signed JWT access/refresh tokens.

## Reporting a Vulnerability

If you discover a security vulnerability or a PII anonymization bypass:

1. **Do not open a public GitHub issue** with exploit details or real patient data.
2. Report it privately using **GitHub Security Advisories** (`Security` tab → `Report a vulnerability`) on this repository, or contact the maintainer via GitHub (`@kemberl1`).
3. Include a minimal **synthetic** reproduction (never use real patient records).

We aim to acknowledge reports within 72 hours and prioritize fixes for PII-gate bypasses and authentication issues.

## Self-Hosting Security Checklist

- Generate strong random values for `POSTGRES_PASSWORD` and `JWT_SECRET` in `.env` (never commit `.env`).
- Change the initial seeded admin password immediately on first login.
- Keep PostgreSQL and Qdrant bound strictly to the internal Docker network (as configured in `docker-compose.prod.yml`).
- Never commit clinical corpora (`Документы/`, `data/corpus/`) to git.
