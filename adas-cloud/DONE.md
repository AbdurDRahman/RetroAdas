# DONE — completed cloud work

Newest first. A task moves here from `TASKS.md` when it's closed (step 5 of the loop in
"How work is organized" in `README.md`).

Entries stay short. Design decisions are written in `docs/design.md` (decision log,
section 13), so an entry only points there. **Decided** is for the things the design
doesn't hold: how a tool is set up, what was rejected, what to remember next time. The
full detail of a change is in its commit.

Entry template:

```
### C-xxx Title — YYYY-MM-DD — <short sha>
- **Changed:** one or two lines.
- **Decided:** what `docs/design.md` doesn't already record (or "design section N").
- **Follow-ups:** new task IDs added to TASKS.md (or —)
```

---

### C-124 Go 1.27 — 2026-11-28 — `d70e719`
- **Changed:** `go.mod` from `go 1.24` to `go 1.27.0` plus `toolchain go1.27.4`; goose v3.26.0 → v3.30.2 (needs Go 1.26), testify v1.11.0 → v1.12.1; `README.md` says how to move to a newer Go and newer dependencies.
- **Decided:** `go` is the minimum version and `toolchain` the exact one everybody builds with; an older local Go fetches it by itself (`GOTOOLCHAIN=auto`), so nothing is installed by hand; Go and the dependencies are checked at each stage boundary like the database image (C-201, C-302), not by Dependabot. Also: like PostGIS in C-122, Go 1.24 had been chosen without checking and was out of security support; goose's API did not change.
- **Follow-ups:** — (C-201 and C-302 gained the Go check)

### C-104 Handshake — 2026-11-28 — `3205e4e`
- **Changed:** `handshake.Handle` checks a device's ID and key through `devices.Authenticate` and returns only `device_id` and `device_type`; refusals are the named errors `ErrUnauthorized` and `ErrDeviceRevoked`; the old polling fields are gone.
- **Decided:** design section 8. Also: a database failure is returned as an error, never as `ErrUnauthorized` (tested by aborting the transaction with `SELECT 1 / 0` first); the handshake route goes through C-105's authentication middleware like every route, so the device is checked twice once per boot (user's call).
- **Follow-ups:** — (C-105 gained the handshake's error mapping)

### C-121 Road-following tests on a zigzag and beside parallel roads — 2026-11-28 — `0fab14f`, `20886a9`
- **Changed:** test data from two roads in Sardinia (the SP51's zigzag of 19 hairpins; the SS131's carriageways and a service road beside them) and tests in `real_road_hairpins_test.go` and `real_road_parallel_test.go`; test trails are recorded like a device's, and test headings are the road's direction at the vehicle's spot (the tangent).
- **Decided:** design section 5. Also: geography `ST_LineSubstring` is wrong on lines of several segments in PostGIS 3.5.2 (bug 5874, which led to C-122), so the trail helper samples the whole road in one `ST_LineInterpolatePoints` pass (one interpolation per meter took the tests from 2 to 42 seconds); a heading towards a point 10 meters ahead is turned into a bend by up to about 30° and made tip cases fail that a real receiver would pass; the M-2 circle case at 120 meters was dropped, because the pothole sits at the circle's edge there; the reach experiments ran outside the repository, and their numbers are in C-123.
- **Follow-ups:** C-123

### C-122 Database image upgraded and pinned exactly — 2026-11-27 — `2364a5c`
- **Changed:** `17-3.5` (a tag no longer updated: Postgres 17.5, PostGIS 3.5.2) → `postgis/postgis:18-3.6` (Postgres 18.6, PostGIS 3.6.4) by tag and digest, in `docker-compose.yml` and the GitHub workflow; volume mounted at `/var/lib/postgresql`; `README.md` says how to move to a newer image.
- **Decided:** design section 9. Also: the old version was chosen from memory, never checked on Docker Hub, so C-003's "3.5.2 is pinned" was never true of a bare tag; `docker buildx imagetools inspect` reads a tag's versions without downloading it; the job's database was reproduced locally with `docker run` before pushing.
- **Follow-ups:** — (C-201 and C-302 gained the image check)

### C-118 Road-following search — 2026-11-15 — `d5ceba9`, `9532592`
- **Changed:** `FindNearby` also returns hazards whose approach path passes the vehicle in its direction of travel, with the distance by road; every hazard is marked `road` or `straight_ahead`; tests on drawn shapes and on 5 kilometers of the M-2 through the Salt Range (`internal/hazards/testdata/`, from OpenStreetMap).
- **Decided:** design section 5 (no limit on the distance along a path and returning hazards whose paths don't match are the user's calls). Also: on the real bends the circle alone missed the pothole at 3 of 6 places and the paths found it at all 6, within 2 meters by road; no mapped road runs beside that stretch, so the parallel-road case moved to C-121; a service road still matches for its first 60 meters, while it is within 20 meters of the motorway; one test may not open a second transaction while the first holds a tag's lock (the run hangs); tests that passed at once were checked by breaking the code on purpose.
- **Follow-ups:** C-121 (parallel road, tight hairpin); C-105 returns `matched_by`; C-120 gained the "each answer replaces the list" rule

### C-117 Approach trails on reports — 2026-11-15 — `7c5a153`, `5d372ea`
- **Changed:** a report can carry a trail; `ProcessReport` refuses an invalid one whole (`ErrInvalidApproachPath`) and stores a valid one as an approach path of the hazard, unless the hazard already has that route or the device has added its 2; migration 004 adds `hazard_approach_paths` and `hazard_approach_path_counts`.
- **Decided:** design sections 5 and 7. Also: PostGIS measures the trail, so there is one measure of distance; the same-route check cuts the new trail every 10 meters (`ST_Segmentize`) and compares lines; the device's count is one `INSERT ... ON CONFLICT DO UPDATE ... WHERE` statement, refused when no row changes; a test pins the path table's exact columns so a device or time column can't be added by accident; when a new test only fails to compile, add the missing field alone and run it again to see it fail on behaviour.
- **Follow-ups:** — (C-105 maps the new error and returns `approach_path_stored`; C-119 gained the note about simultaneous additions)

### C-103 Straight-ahead search (`FindNearby`) — 2026-11-15 — `a1dc792`
- **Changed:** `hazards.FindNearby` returns the live hazards in the circle ahead (nearest first, at most 100, own direction only, a centered circle below 5 kilometers per hour) with the next poll values; `hazards.PollingRules` with defaults, validation and four optional environment variables in `config/`.
- **Decided:** design section 5. Also: the lookahead distance, search radius and poll distance are equal today but each has its own method and variable (user's call); PostGIS needs `::double precision` on parameters passed to `ST_Project`; an empty tag list must be `[]string{}`, because `nil` reaches Postgres as unknown and leaves the direction filter on; steps are one behaviour with failing tests first, not one query clause.
- **Follow-ups:** — (C-105 gained the query checks, passing the polling rules, and whole-meter rounding; C-118 builds on this search)

### C-116 Simultaneous reports — 2026-11-11 — `6637fc6`
- **Changed:** `ProcessReport` takes a Postgres advisory lock for the report's tag before looking for a match; a test releases 8 reports of one new pothole at the same instant and expects 1 hazard with 8 confirmations.
- **Decided:** design section 6. Also: a test for a timing problem must be seen failing — the first version passed by accident because opening connections staggered the reports, so transactions are now opened before the start signal; after the fix it was run 30 times in a row.
- **Follow-ups:** — (C-105: one short transaction per report; C-106: request time limit; C-309: the finer lock)

### C-102 Deduplication on write (`ProcessReport`) — 2026-11-11 — `74de0a7`
- **Changed:** `hazards.ProcessReport` refuses invalid reports with named errors, finds the nearest live match (same tag, the tag's radius, same direction where it matters), then creates, confirms or recognizes a repeat; 33 test cases.
- **Decided:** design sections 4 and 6. Also: `ON CONFLICT DO NOTHING` on `hazard_confirmations` decides "new device or repeat" in one statement; inside one transaction `now()` never moves, so tests seed a hazard with a different expiry (1 hour) to see a reset; tests that pass at once were checked by breaking the query on purpose.
- **Follow-ups:** — (C-105 maps the named errors; C-103 reuses the direction threshold)

### C-115 Event-tag registry and hazard schema — 2026-11-10 — `4ff33d3`, `630636b`, `f1a7b55`
- **Changed:** the tag registry in `internal/hazards/event_tags.go`; `hazards` gains `source`, its checks and identity ids (migration 002, edited in place); new `hazard_confirmations` table (migration 003). C-102 was split into C-115, C-102 and C-116.
- **Decided:** design sections 4, 6 and 9 — including the direction rule (user's call) and the device foreign keys. Also: a `CHECK` lets "unknown" through, so a rule about an optional column must say `IS NOT NULL` itself; table tests start from a valid row and change one thing.
- **Follow-ups:** — (C-103 gained the direction-filter question)

### C-101 Device authentication — 2026-11-10 — `b8aac77`, `d177efe`, `26e266e`
- **Changed:** `devices.HashAPIKey` and `devices.Authenticate` (one lookup, one path, returns the device type); `API_KEY_PEPPER` in `config.Load`, plus `config.LoadDatabaseURL` for `cmd/migrate`; a `device_type` check in migration 001.
- **Decided:** design section 7. Also: the pepper is passed to `Authenticate` as a parameter, so tests use a fixed test pepper and need no environment variable; the timing rule is kept by the shape of the code (a fake hash for unknown devices), not by a timing test; Argon2id was considered and rejected for the same reasons as bcrypt (it would be the right choice for user passwords).
- **Follow-ups:** — (C-107 gained the "stored value is never the raw key" test; C-105 passes the pepper from the config)

### C-206 Checks on every push (continuous integration) — 2026-11-10 — `1085f7f`
- **Changed:** `../.github/workflows/adas-cloud-tests.yml` runs the formatting check, `go vet`, the build and `go test ./...` against PostGIS on every push that touches `adas-cloud/`. First run on GitHub: green, about 50 seconds.
- **Decided:** moved up from Stage 2 because it is cheap. A test for a function that isn't written yet starts with `test.Skip("C-xxx: ...")`, so a red result always means a real problem; the task's first step removes that line.
- **Follow-ups:** —

### C-005 Migration runner — 2026-11-10 — `ad4c921`
- **Changed:** `database.Migrate` (goose, `.sql` files built into the program) and `cmd/migrate`; the entry point calls `/app/migrate`; the database init script only creates `adas_test`; tests migrate `adas_test` themselves.
- **Decided:** design section 9. Also: goose v3.26.0 is the newest release that works with Go 1.24; a new migration's file name must be added to `expectedMigrationFileNames` in `database/migrate_test.go`; the migration tests need a database user that may create databases.
- **Follow-ups:** — (C-112 builds `/app/migrate`; C-304's Job runs it)

### C-001 Finalize the backend design — 2026-11-04 — `30be8c6`
- **Changed:** `docs/design.md` agreed section by section; the feature spec, `TASKS.md` (C-101 … C-114) and the k6 polling script brought in line; the two early drafts marked superseded; C-108 (deleting expired hazards) removed.
- **Decided:** everything is in the design's decision log (section 13).
- **Follow-ups:** the Jetson detection code needs the "report each hazard once" rule (outside `adas-cloud`; pass it to whoever owns it).

### C-006 Refactor the codebase to the naming rules — 2026-10-11 — `376fdb0`
- **Changed:** every abbreviated name spelled out across Go, JSON fields, query parameters, database columns and indexes, environment variables, scripts and test data; `database/testing` → `database/testdatabase`; compose service `db` → `database`.
- **Decided:** design section 12. Also fixed a C-003 bug: the database health check now uses TCP (`pg_isready -h 127.0.0.1`), because over the Unix socket it reported "healthy" while the image's temporary start-up server was still running.
- **Follow-ups:** C-106 gained connection reuse and gzip responses.

### C-003 Local Postgres+PostGIS in Docker — 2026-10-11 — `376fdb0`
- **Changed:** `docker-compose.yml` with `postgis/postgis:17-3.5`, a named volume, a health check and statement logging; an init script that creates `adas_test`; `.gitignore` covers `.env`.
- **Decided:** Postgres 17.5 + PostGIS 3.5.2 is pinned, and Stages 2 and 3 must run the same version. `.env` is loaded by the shell (`set -a; source .env; set +a`), never by the program (`godotenv` rejected), so the program reads plain environment variables in every stage. The init script is mounted as a single file so the image's own `10_postgis.sh` still runs first. Statement logging is for development only.
- **Follow-ups:** —

### C-004 Make the test suite compile (red, not broken) — 2026-10-11 — `376fdb0`
- **Changed:** the `seedDevice` and `seedHazard` fixtures take `*sql.Tx`, so the tests compile.
- **Decided:** fixtures share the test's transaction, because seeded rows are uncommitted and only that transaction can see them. A shared query interface, if any, is decided in C-105.
- **Follow-ups:** —

### C-002 Real module path + dependency lockfile — 2026-10-11 — `376fdb0`
- **Changed:** module path `github.com/AbdurDRahman/RetroAdas/adas-cloud`, Go 1.24, `go.sum` created.
- **Decided:** the module path follows the repository layout (repository + `adas-cloud/` folder).
- **Follow-ups:** —

### C-000 Workflow files + staged roadmap — 2026-10-06 — `376fdb0`
- **Changed:** added `TASKS.md`, `DONE.md`, `CLAUDE.md` and the `docker-entrypoint.sh` skeleton.
- **Decided:** the loop pick → discuss → code → verify → close; the stages laptop → single Azure VM → Kubernetes; the entry point runs migrations only when `RUN_MIGRATIONS=true`, so Stage 3 can run them once from a Job.
- **Follow-ups:** —
