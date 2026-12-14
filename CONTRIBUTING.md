# Contributing to PsyNote

Thank you for your interest in contributing to PsyNote!

## Important Privacy Rule

**Never include real patient data, real names, or real clinical notes** in issues, pull requests, commit messages, or test fixtures. All test cases must use clearly synthetic data.

## Development Setup

```bash
git clone https://github.com/kemberl1/psynote.git
cd psynote
cp .env.example .env
docker compose up --build
```

See [README.md](README.md) for environment variables and port configuration.

## Running Tests

### Go API Gateway & PII Anonymizer

```bash
cd services/gateway && go test ./... -v -count=1
```

### Python RAG Service

```bash
cd services/rag && python -m pytest tests/ -v
```

### React / TypeScript Frontend

```bash
cd frontend && npm test
```

## Pull Request Guidelines

1. Keep PRs focused and small where possible.
2. Add or update unit tests for any changes to the PII anonymizer (`services/gateway/internal/anonymizer/`), RAG pipeline (`services/rag/`), or frontend utilities (`frontend/src/lib/`).
3. Ensure all existing tests pass before requesting review.
4. For security-sensitive changes or PII-gate bypasses, see [SECURITY.md](SECURITY.md).
