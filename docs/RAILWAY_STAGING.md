# Railway staging — Quản gia tài chính Web PWA

Dedicated Railway project: `financial-steward-pwa` (LYNX AI's Projects).
Project ID: `ca0894e7-cebf-4d27-b1e0-912a43067812`
Environment: `staging` (id: `baa6c081-a7fb-4639-9ad1-d80d54855ccb`).

Services:
- `Postgres`: dedicated Railway PostgreSQL template, private connection.
- `api`: Go API, Dockerfile: `backend/Dockerfile`, root: `backend/`, health endpoint `/healthz`.
- `frontend`: Flutter Web at `/`; React compatibility UI at `/legacy/`, Dockerfile: `Dockerfile`, root: `/`, healthcheck `/`.

Endpoints:
- Web: https://quan-gia.codelocal.cloud
- API: https://api-quan-gia.codelocal.cloud
- API healthcheck: https://api-quan-gia.codelocal.cloud/healthz
- OAuth protected resource: https://api-quan-gia.codelocal.cloud/.well-known/oauth-protected-resource/mcp

Staging variables (never commit actual passwords or connection URLs):
- `api`: `DATABASE_URL=${{Postgres.DATABASE_URL}}`; `APP_ENV=production`; `CORS_ORIGINS=https://quan-gia.codelocal.cloud`; `PORT=8080`.
- `api`: `MCP_PUBLIC_ORIGIN=https://api-quan-gia.codelocal.cloud` (OAuth issuer and MCP resource are on the same origin).
- `frontend`: `VITE_API_URL=https://api-quan-gia.codelocal.cloud`; `PORT=8080`.

Deploy explicitly to staging (avoid deploying other environments):
```bash
railway environment link staging
railway up ./backend --path-as-root --service api --environment staging --detach
railway up --service frontend --environment staging --detach
railway deployment list --service api --environment staging --json
railway deployment list --service frontend --environment staging --json
```

## Flutter cutover

The root Dockerfile compiles Flutter 3.41.2 as the primary web entry. The existing VITE_API_URL build variable is forwarded to Flutter API_URL (optional explicit API_URL override); both must target the same HTTPS API. React remains available at /legacy/ until Flutter has full parity. No backend or database migration is required. Users may need to sign in again; Flutter currently holds its token in memory. The retired React root service worker is unregistered and its own static caches are removed. Do not remove the legacy path until advanced finance and MCP UI parity is verified.

## Staging acceptance checks

Run `npm run smoke:staging` to execute 20 automated integration checks against HTTPS frontend, API, PostgreSQL, login, logout, revision-conflict protection, PWA assets and CORS. The disposable account is deleted automatically. Run the same suite manually via the GitHub Actions `Staging integration smoke test` workflow (`workflow_dispatch`).

On iPhone, open the staging website in Safari, use Share > Add to Home Screen, launch the standalone app and test login and navigation on the actual device. Chrome Android: choose Install app. There is no connected mobile test device at present, so real-device install testing remains an acceptance gate.

## Deployment gates / unfinished dependencies

- PostgreSQL has a mounted persistent volume, but point-in-time recovery is **not enabled**; confirm and provision a backup plan before production. Do not assume persistence is a backup.
- Email verification, password reset, MFA, shared/distributed auth throttling and operational monitoring still require implementation and (for emails) a provider integration.
- Do not store real financial information in staging. The login screen displays an explicit staging warning.
- Do not automatically connect the API service to GitHub without first setting its repo root to `/backend`; current deployments use explicit `railway up` to avoid a broken root-path build.
- API integration tests use synthetic accounts only; device-specific installation, notifications and accessibility still need testing.
- `APP_ENV=production` on staging enables server security checks but does not mean production approval.
### Chuẩn bị dữ liệu tài chính

Mặc định API chạy một lượt sau khi khởi động. Xem log `financial backfill: ready=N failed=M`: ready chỉ đếm sổ cần xử lý và đã commit trong lượt này, không đếm sổ đã khớp mốc hoặc đang khóa. failed gồm lỗi đọc/ghi, timeout và đối soát. Không ghi ID hoặc số tiền trong dòng này. Giới hạn 30 giây mỗi tài khoản, xử lý tuần tự. Chạy lại bằng khởi động lại API; muốn dừng tác vụ nền đặt `FINANCE_BACKFILL=0` rồi triển khai lại. Không xóa checkpoint hoặc ledger_pairs. Tắt tác vụ không tắt đối soát và cập nhật chỉ mục trong đường ghi thông thường.
