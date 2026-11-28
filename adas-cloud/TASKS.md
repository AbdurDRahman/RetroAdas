# TASKS — remaining cloud work

Work happens in the loop described in `README.md` ("How work is organized"): **pick → discuss → code → verify → close**.
When a task is closed it is **removed from this file** and logged in `DONE.md`.

Pick top-down within the current stage unless **Depends on** says otherwise. Never widen a
task's scope mid-flight — add a new task at the right place instead.

Task template:

```
### C-xxx Title
- **Goal:** one or two sentences — the why.
- **Done when:** testable acceptance criteria.
- **Touches:** files/dirs expected to change.
- **Depends on:** task IDs (or —).
- **Discuss:** decisions to settle in the discuss step, before any code.
- **Who:** me | claude | tbd   (claude = written via /code-with-me)
```

ID ranges: `C-0xx` Stage 0, `C-1xx` Stage 1, `C-2xx` Stage 2, `C-3xx` Stage 3. Tasks moved to
Stage X keep their IDs.

---

## Stage 0 — Foundations

All Stage 0 tasks are done (see `DONE.md`).

---

## Stage 1 — Laptop (core API, all features, docker compose)

### C-125 Database driver: pgx
- **Goal:** fewer network round trips per query once the database is on its own server (Stage 3). `lib/pq` prepares every query with parameters in a round trip of its own before running it (two per query), and is in maintenance mode; pgx runs a repeated query in one.
- **Done when:** the server, the migration runner and the tests use pgx through its `database/sql` adapter (`github.com/jackc/pgx/v5/stdlib`), so the code keeps `*sql.DB` and `*sql.Tx`; `pq.Array`, `*pq.Error` and `pq.QuoteIdentifier` are replaced; `lib/pq` is gone from `go.mod`; all tests pass.
- **Touches:** `database/connection.go`, `database/testdatabase/`, `database/*_test.go`, `internal/hazards/` (arrays), `go.mod`.
- **Depends on:** —
- **Discuss:** pgx's statement cache and how it behaves with goose and with a connection pooler later (PgBouncer is in C-309); how arrays are passed; how the tests read a Postgres error code.
- **Who:** tbd

### C-105 HTTP layer
- **Goal:** expose the three endpoints over HTTP with consistent authentication, validation and errors.
- **Done when:** `POST /v1/devices/handshake`, `POST /v1/hazards` (including the optional approach path from C-117), `GET /v1/hazards` are routed in `cmd/server`; authentication middleware reads `X-Device-Id` / `X-Api-Key` (same as the k6 scripts) and calls `devices.Authenticate` with `configuration.APIKeyPepper`, on every route, the handshake included (its own check repeats it once per boot, user's call); the handshake handler calls `handshake.Handle` and maps `ErrUnauthorized` → 401 `unauthorized`, `ErrDeviceRevoked` → 403 `device_revoked`, anything else → 500; status codes, bodies and the error shape follow `docs/design.md` section 8 (`created` → 201, `confirmed` / `already_reported` → 200; `source` derived from the device type); the `POST /v1/hazards` handler runs each report in **its own short transaction** (begin, `ProcessReport`, commit — nothing slow inside, because other reports of the same tag wait for it, C-116), checks only the request's shape, builds a `hazards.Report` (optional fields as pointers; `ReportedBy` and `DeviceType` from authentication) and maps `ProcessReport`'s named errors: `ErrUnknownEventTag` → 400 `unknown_event_tag`, `ErrEventTagNotAllowed` → 403 `event_tag_not_allowed`, `ErrInvalidConfidence` and `ErrInvalidApproachPath` → 400 `invalid_request`, anything else → 500; the response carries `approach_path_stored`; each hazard in a search answer carries `matched_by`; the `GET /v1/hazards` handler refuses a missing, non-numeric, not-a-number or out-of-range latitude, longitude, heading or speed with `400 invalid_request`, calls `hazards.FindNearby` with `configuration.PollingRules`, and writes `distance_meters` and `poll_distance_meters` as whole meters; handler tests use `httptest`.
- **Touches:** `cmd/server/main.go`, new `internal/httpapi/` (or similar), core package signatures.
- **Decided in Discuss (2026-11-28):** reads go straight to the connection pool, to save round trips once the database is on its own server: `hazards.FindNearby`, `devices.Authenticate` and `handshake.Handle` take a small interface that `*sql.DB` and `*sql.Tx` both satisfy; `hazards.ProcessReport` keeps `*sql.Tx` (its tag lock lasts only as long as a transaction) and runs through one `runInTransaction` function, which tests replace with one that uses the test's rolled-back transaction; handlers live in `internal/httpapi/` on the standard `http.ServeMux`; unknown fields in a report body are refused; speed must be 0 or more with no upper limit; an unknown path or method gets the router's plain-text 404 or 405, written down in `docs/design.md` section 8.
- **Depends on:** C-104, C-125
- **Discuss:** —
- **Who:** tbd

### C-106 Server hardening
- **Goal:** make the server behave well in a container and behind a load balancer.
- **Done when:** read/write/idle timeouts set; every request has a time limit that also cancels its database work, so a report stuck waiting for the tag lock (C-116) is cut off instead of piling up; graceful shutdown on SIGTERM; `GET /healthz` (process up) and `GET /readyz` (database ping); structured logs via `log/slog` (request ID, status, latency, no secrets, and **never coordinates together with a device ID** — `docs/design.md` section 7); request body size limit; every response carries `X-Instance-Id` (hostname by default — needed for the Stage 3 demo); database connection pool limits come from `config`; **connections are reused** (HTTP keep-alive / HTTP/2 idle timeout long enough to span the time between polls, so a vehicle pays the TLS handshake once, not every poll); **responses are gzip-compressed** when the client sends `Accept-Encoding: gzip` (list responses repeat every field name per hazard).
- **Touches:** `cmd/server/main.go`, `config/config.go`, `.env.example`.
- **Depends on:** C-105
- **Discuss:** log format (JSON vs text); idle timeout value vs time between polls (a load balancer in front may impose its own); whether keep-alive / gzip are handled by the Go server or by the reverse proxy (Stage 2) / ingress (Stage 3) — likely both configured, proxy wins.
- **Who:** tbd

### C-107 Device provisioning CLI
- **Goal:** create and revoke devices without hand-written SQL — needed for real units, the mobile app, and k6.
- **Done when:** `go run ./cmd/provision create --type jetson_unit` prints a new `device_id` + raw key **once** and stores only the hash; `revoke <device_id>` works; it reuses `devices.HashAPIKey` from C-101; a test checks that the stored value is never the raw key.
- **Touches:** `cmd/provision/`, `internal/devices/`.
- **Depends on:** C-101
- **Discuss:** — (formats decided in C-001: `device_id` = type prefix + 8 random hexadecimal characters, e.g. `jetson-4f9c2a1b`; key = 32 random bytes as URL-safe base64, shown once).
- **Who:** tbd

### C-109 Crash auto-post (Feature 3 integration)
- **Goal:** a confirmed crash, sent by the Jetson as `event_tag: "accident"`, shows up for nearby cars.
- **Done when:** the contract in `../adas-automatic-crash-detection/CLAUDE.md` is confirmed with the team; `accident` is on the allow-list with its TTL; an end-to-end handler test posts an accident and finds it via `GET /v1/hazards`.
- **Touches:** `internal/hazards/`, handler tests, `docs/design.md`.
- **Depends on:** C-105
- **Discuss:** should crashes skip dedup or use a smaller radius? Any extra fields (severity)? Is the auto-post agreed by the team (it's flagged "needs confirmation" in the feature spec)?
- **Who:** tbd

### C-110 Abuse controls
- **Goal:** stop spam or false reports from undermining trust, without breaking statelessness.
- **Done when:** per-device rate limit on `POST /v1/hazards` kept in the database (`docs/design.md` section 10: a counter table, about 60 reports per device per hour, `429 rate_limited` with `Retry-After`); tests cover it. (Stopping one device from inflating `confirmations` is done by `hazard_confirmations` in C-102.)
- **Touches:** a new migration for the counter table, `internal/hazards/`, middleware.
- **Depends on:** C-102, C-105
- **Discuss:** fixed or sliding time window for the counter; how old counter rows are cleaned up. (Decided in C-001: per-device limit in the database, per-IP limits at the proxy / ingress in Stage 2/3; GET needs full authentication.)
- **Who:** tbd

### C-112 Container image
- **Goal:** the server ships as one small image used unchanged in all three stages.
- **Done when:** multi-stage `Dockerfile` (Go build → small runtime image) builds both `cmd/server` and `cmd/migrate` into `/app/server` and `/app/migrate` (the path `docker-entrypoint.sh` calls); uses `docker-entrypoint.sh` as `ENTRYPOINT`; `api` service added to `docker-compose.yml`; `docker compose up` gives a working API on :8080 with migrations applied.
- **Touches:** `Dockerfile`, `.dockerignore`, `docker-compose.yml`, `docker-entrypoint.sh`.
- **Depends on:** C-005, C-106
- **Discuss:** runtime base (distroless vs alpine — the entrypoint needs `/bin/sh`, and `pg_isready` if `WAIT_FOR_DATABASE` is used).
- **Who:** tbd

### C-113 Local k6 baseline
- **Goal:** prove the full stack works under simulated fleet traffic before touching Azure.
- **Done when:** both k6 scripts run via the `grafana/k6` Docker image against the compose stack using keys from C-107; burst test shows deduplication (N devices give 1 row with `confirmations` = N, because the first reporter counts — `docs/design.md` section 6); each virtual device sends its own key (keys are per device, so the burst script's single shared `API_KEY` cannot work); p95 latency + error rate recorded in `docs/results.md`.
- **Touches:** `load-tests/k6/*`, `docs/results.md`.
- **Depends on:** C-107, C-112
- **Discuss:** how the scripts receive one `device_id` + key per virtual device (for example a file written by the C-107 tool); scenario sizes.
- **Who:** tbd

---

## Stage 2 — Single Azure VM

### C-201 Provision the VM
- **Goal:** one VM that runs the same compose stack as the laptop.
- **Done when:** VM up (size + region recorded), NSG allows only 22/80/443, Docker installed, SSH key access only; the database image checked for a newer digest, and Go and the dependencies for newer releases, before the first deploy (`README.md`, "Moving to a newer database image" and "Moving to a newer Go and newer dependencies"); steps written in `docs/deploy-vm.md`.
- **Touches:** `docs/deploy-vm.md`, optional `deploy/vm/` scripts.
- **Depends on:** C-113
- **Discuss:** VM size vs credits; Postgres on the same VM for now (yes, per feature-2).
- **Who:** tbd

### C-202 Image registry + build/push
- **Goal:** the VM (and later the cluster) pulls versioned images rather than building on the server.
- **Done when:** image pushed to GHCR or ACR with a git-sha tag; script/Make target to build+push.
- **Touches:** `Makefile` or `scripts/`, docs.
- **Depends on:** C-112
- **Discuss:** GHCR (free) vs ACR (Azure-native, costs credits).
- **Who:** tbd

### C-203 Production compose on the VM
- **Goal:** a durable deploy: data survives restarts, secrets aren't in git.
- **Done when:** `deploy/vm/docker-compose.prod.yml` with api + postgis (named volume, restart policies, healthchecks); `.env` lives only on the VM; deploy = pull + `up -d`.
- **Touches:** `deploy/vm/`, `docs/deploy-vm.md`.
- **Depends on:** C-201, C-202
- **Discuss:** keep Postgres port closed to the internet (yes).
- **Who:** tbd

### C-204 HTTPS
- **Goal:** devices send API keys in headers, so plain HTTP isn't acceptable outside the laptop.
- **Done when:** reverse proxy in front of the API terminates TLS; HTTP redirects to HTTPS; `curl https://.../healthz` works.
- **Touches:** `deploy/vm/` (Caddyfile or nginx conf).
- **Depends on:** C-203
- **Discuss:** domain name available? Caddy auto-TLS needs one; otherwise a self-signed cert and pinned on devices.
- **Who:** tbd

### C-205 Backups + migrations on deploy
- **Goal:** don't lose data, and make schema changes routine.
- **Done when:** nightly `pg_dump` with retention; restore tested once; deploy applies pending migrations via the C-005 runner.
- **Touches:** `deploy/vm/`, docs.
- **Depends on:** C-203, C-005
- **Discuss:** where backups go (VM disk vs Azure Blob).
- **Who:** tbd

### C-207 k6 against the VM + sharing-time KPI
- **Goal:** measure the deployed system against the Feature 2 KPIs.
- **Done when:** both k6 scripts run from the laptop against the VM over HTTPS; results in `docs/results.md` for both halves of the redefined sharing key performance indicator:
  - **report → queryable on the server** (POST by device A, then an immediate GET finds it): target ≤ 3 seconds;
  - **worst-case staleness** for a polling car: bounded by time between polls (or the stationary fallback timer).
- **Touches:** `load-tests/k6/`, `docs/results.md`.
- **Depends on:** C-204
- **Discuss:** k6 polling model that follows the speed-based poll distance.
- **Who:** tbd

---

## Stage 3 — Multi-server Kubernetes

### C-301 Choose the Kubernetes flavor
- **Goal:** decide how the multi-server cluster is built.
- **Done when:** decision + credit-cost estimate recorded in `DONE.md`.
- **Touches:** `docs/deploy-k8s.md`.
- **Depends on:** C-207
- **Discuss:** k3s on Azure VMs (cheap, hands-on) vs AKS (managed, more credits) vs kubeadm (most realistic, heaviest); node count and size.
- **Who:** tbd

### C-302 Postgres on its own VM
- **Goal:** split the database from the API, as planned in feature-2 — only `DATABASE_URL` changes.
- **Done when:** database VM running the pinned database image (checked for a newer digest first, and Go and the dependencies for newer releases, as in C-201), data migrated from the Stage 2 VM, reachable only from cluster nodes; the API pool sized so replicas × `max_open_conns` < `max_connections`.
- **Touches:** `deploy/`, `config/` (pool settings), docs.
- **Depends on:** C-301
- **Discuss:** Postgres in Docker vs native on the database VM.
- **Who:** tbd

### C-303 Provision the cluster
- **Goal:** control plane + workers running and reachable.
- **Done when:** nodes joined and `Ready`; `kubectl` works from the laptop; private networking to the database VM.
- **Touches:** `deploy/k8s/` scripts, docs.
- **Depends on:** C-301
- **Discuss:** depends on C-301.
- **Who:** tbd

### C-304 Kubernetes manifests
- **Goal:** run the same image as N identical replicas.
- **Done when:** Deployment (replicas, resources, liveness `/healthz`, readiness `/readyz`, `RUN_MIGRATIONS=false`), Service, ConfigMap, Secret, and a migration Job (runs `/app/migrate` from the same image, C-005); `kubectl apply` brings it up from scratch.
- **Touches:** `deploy/k8s/`.
- **Depends on:** C-302, C-303, C-106
- **Discuss:** plain YAML vs Kustomize; how the migration Job is run before rollout.
- **Who:** tbd

### C-305 Ingress + TLS
- **Goal:** one HTTPS entry point load-balancing across the pods, with no sticky sessions.
- **Done when:** Ingress (Traefik on k3s / nginx / Azure LB) with TLS; responses show different `X-Instance-Id` values.
- **Touches:** `deploy/k8s/`.
- **Depends on:** C-304
- **Discuss:** cert-manager vs manual cert; ingress-level rate limiting (ties into C-110).
- **Who:** tbd

### C-306 Horizontal Pod Autoscaler
- **Goal:** scale replicas with load automatically.
- **Done when:** metrics-server installed; HPA on CPU; scaling observed under k6 load.
- **Touches:** `deploy/k8s/`.
- **Depends on:** C-305
- **Discuss:** min/max replicas; CPU target.
- **Who:** tbd

### C-307 Archive expired hazards
- **Goal:** expired hazards are kept in `hazards` until now (decided in C-001, `docs/design.md` section 6); at the end of the project, move them to a separate archive store so the live table stays small while the history is kept.
- **Done when:** an archive command moves hazards past expiry (plus their confirmations) into the archive store in one transaction, is safe to run on several replicas at once, and runs on a schedule (Kubernetes CronJob); if the contribution score (C-111) exists by then, it still counts archived hazards; logs show how many rows moved.
- **Touches:** `cmd/archive/` (or a flag), `internal/hazards/`, a migration or second database, `deploy/k8s/`.
- **Depends on:** C-102, C-304 (and C-111, in Stage X, only if it is done first)
- **Discuss:** separate database vs separate table or schema in the same database; how long after expiry a hazard is moved; schedule.
- **Who:** tbd

### C-308 Scalability demonstration
- **Goal:** visibly show request distribution and flat latency as load increases — the Feature 2 demo.
- **Done when:** k6 ramp scenario; results show `X-Instance-Id` distribution and p95 latency vs replica count (1 → 2 → 3+); written up in `docs/results.md`; teardown script destroys the cluster to save credits.
- **Touches:** `load-tests/k6/`, `docs/results.md`, `deploy/k8s/teardown.*`.
- **Depends on:** C-306
- **Discuss:** what charts/tables the demo needs for the FYP report.
- **Who:** tbd

### C-309 Future-work notes
- **Goal:** record what we deliberately left out.
- **Done when:** `docs/future-work.md` covers PgBouncer, read replicas, remembering a successful authentication for a few seconds per replica (one round trip less per request; a revoked device keeps working that long, a design decision), merging `FindNearby`'s two queries into one statement, a finer report lock (per tag and map cell, if one tag ever nears about 190 reports per second — `docs/design.md` section 6), and anything else found along the way, each with a "when it would be needed" trigger based on our measured numbers.
- **Touches:** `docs/future-work.md`.
- **Depends on:** C-308
- **Discuss:** —
- **Who:** tbd

---

## Stage X — Extensions (place in the order not decided yet)

Tasks that extend features already working, moved out of Stage 1 so it can finish. Where this
stage goes among the others is decided later.

### C-123 False road matches beside a path, going the same way
- **Goal:** a vehicle on another road that runs within 20 meters of a hazard's path, in the same direction, is told the hazard is on its road (`road`); it should get at most `straight_ahead`. Found in C-121 on two real roads, each with a skipped test: on the SP51 zigzag, the leg above a pothole (17 to 21 meters from the pothole's leg, about 25 meters of road); on the SS131, the service road beside the carriageway (14 to 19 meters away, about 1,500 meters of road).
- **Measured in C-121** (an experiment outside the repository: the vehicle's position off sideways with a spread of 4 meters, the trail's off by about 4 meters drifting slowly, 50 drives per case; polls every 150 meters at 30 kilometers per hour on the SP51, 233 meters at 70 on the service road, 333 meters at 100 on the carriageway):

  | Reach | SP51 drives down falsely told `road` | SS131 service road drives falsely told `road` | SP51 polls driving up missed | SS131 carriageway polls missed |
  |---|---|---|---|---|
  | 20 meters (today) | 7 of 50 | 49 of 50 | 9 of 334 | 0 of 150 |
  | 15 meters | 1 of 50 | 37 of 50 | 9 of 334 | 0 of 150 |
  | 12 meters | 1 of 50 | 20 of 50 | 13 of 334 | 2 of 150 |
  | 10 meters | 0 of 50 | 15 of 50 | 24 of 334 | 3 of 150 |

  At every reach, no drive towards the hazard went without a `road` warning.
- **Done when:** either the skipped C-121 tests pass, or the limit is accepted and written in `docs/design.md` section 5 with its measured size, and the tests are changed to record it.
- **Touches:** `internal/hazards/road_following_search.go`, `internal/hazards/real_road_*_test.go`, `docs/design.md` section 5 (and section 8 if the poll request changes).
- **Depends on:** —
- **Discuss:** accept or fix. A smaller reach fixes the zigzag but not a road 14 meters away, because the vehicle's and the trail's errors together spread about 5 meters. Other options: the vehicle sends its last few breadcrumbs with each poll and the server also requires them to follow the path (fixes the zigzag, where the vehicle arrives from another direction; unproven for a truly parallel road; more data per poll, and location history in every request, section 7); map matching (rejected for now in section 5); accepting that roads going the same way less than about 20 meters apart can't be told apart by position. Whether to keep the experiment as code in the repository.
- **Who:** tbd

### C-119 Approach trails from passing vehicles
- **Goal:** a device that drives past a known hazard can add its trail to it, so every way of reaching the hazard gets covered quickly — also by devices that may not report that tag, and for hazards first reported without a trail.
- **Done when:** a core function (and its endpoint, with C-105) accepts a hazard ID and an approach path from an authenticated device; the path must end near that hazard; it adds no confirmation and does not reset the expiry; it goes through `addApproachPath`, so the same-route check and the limits per hazard and per device apply; because it does not run under a report's tag lock, two additions to one hazard at the same instant must not leave it with more than 8 paths; tests cover it.
- **Touches:** `internal/hazards/`, handlers, `docs/design.md` section 8.
- **Depends on:** C-105 (for the endpoint)
- **Discuss:** the endpoint's shape; a rate limit; how a device decides it has "passed" a hazard; whether devices need the hazard's own position to decide (they already receive it).
- **Who:** tbd

### C-120 Device contract for approach trails
- **Goal:** the Jetson code and the mobile app record breadcrumbs and send them, in the form the server expects.
- **Done when:** a short contract is written and handed to the owners of the Jetson code and the app: the recording rule and limits in `docs/design.md` section 5 (a point every 25 meters and on a heading change over 30°, a new trail after a positioning gap, no trail with fewer than 2 points), when to send a trail (with a report, and after passing a hazard), the JSON shape, and how to use a search answer (each answer replaces the previous list, so a hazard missing from the newest answer is dropped; `matched_by` and the distance decide how and when to announce a hazard); the feature spec (`../features/feature-2-crowdsourced-hazards.md`) describes the capability.
- **Touches:** `../features/feature-2-crowdsourced-hazards.md`, a note for the device owners.
- **Depends on:** C-119
- **Discuss:** —
- **Who:** tbd

### C-111 Mobile-app support
- **Goal:** the companion app can submit manual reports, show a hazard map, and show the user's contribution score.
- **Done when:** `GET /v1/hazards/map` (bounding box, at most about 20 × 20 kilometers, at most 500 results) and `GET /v1/devices/me/contributions` (raw counts) work as in `docs/design.md` section 8; manual reports are distinguishable (the `source` column from C-102); tests pass.
- **Touches:** `database/migrations/00x_*.sql`, `internal/hazards/`, new handlers, docs.
- **Depends on:** C-105, C-110 (confirmation tracking feeds the score)
- **Discuss:** score formula; per-user vs per-device identity for the app. (Decided in C-001: a manual report's `confidence` is null.)
- **Who:** tbd

### C-114 Mobile-app device registration
- **Goal:** `POST /v1/devices/register` (`docs/design.md` section 7) — phones can't be pre-provisioned like Jetson units, and a key built into the app can be extracted from it. Phones need a way to get their own `device_id` + API key.
- **Done when:** a registration endpoint issues a key to a new phone install (stores only the hash); it is rate limited per source; registered phones are `device_type = mobile_app` and can be revoked like any device.
- **Touches:** `internal/devices/`, new handler, `docs/design.md`.
- **Depends on:** C-105, C-107, C-110
- **Discuss:** abuse controls on registration (rate limit per IP? app attestation is out of scope); (trust level decided in C-001: same as Jetson units; manual reports are marked by `source`).
- **Who:** tbd
