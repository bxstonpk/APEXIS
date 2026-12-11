# 6. Deployment & Operations

## 6.1 ความต้องการของระบบ

- Go 1.26.x
- PostgreSQL (ทดสอบกับ 16)
- Docker (สำหรับ integration test และขึ้นระบบด้วย compose §6.7)

## 6.2 Configuration

อ่านจาก environment ก่อน แล้วเติมจาก `.env` (หาที่ `./.env` และ `../../.env` จึงรันได้ทั้งจาก `apps/backend` และ root) — ค่าใน env จริงไม่ถูกทับ
ตัวอย่างอยู่ที่ [.env.example](../.env.example), ไฟล์ `.env` ถูก ignore จาก git

| ตัวแปร | ค่าเริ่มต้น | หมายเหตุ |
|---|---|---|
| `HTTP_ADDR` | `:8080` | |
| `DATABASE_CONNECTION` | `postgres` | รองรับเฉพาะ postgres |
| `DATABASE_HOST` / `DATABASE_PORT` | `localhost` / `5432` | |
| `DATABASE_USER` / `DATABASE_PASSWORD` | — | `USER` บังคับ |
| `DATABASE_NAME` | — | บังคับ |
| `DATABASE_SSLMODE` | `disable` | `disable` \| `require` \| `verify-full` |
| `JWT_SECRET` | — | บังคับ, อย่างน้อย 32 ตัวอักษร (`openssl rand -base64 48`) |
| `JWT_TTL` | `8h` | รูปแบบ Go duration |
| `JWT_ISSUER` | `erp-api` | |
| `VAT_REGISTRY_URL` | (endpoint ของกรมสรรพากร) | ค้นหาผู้จด VAT — ว่าง = `https://vsinter.rd.go.th/.../getVatInfo`; server ต้องออก internet ได้ (ไม่ได้ = ผู้ใช้กรอกเอง) |
| `INITIAL_ADMIN_USERNAME` | — | อีเมลของผู้ดูแลระบบที่สร้างตอนเริ่มโปรแกรม (ถ้ายังไม่มี) — ต้องตั้งคู่กับ `INITIAL_ADMIN_PASSWORD`; ไม่ตั้งทั้งคู่ = ไม่ seed |
| `INITIAL_ADMIN_PASSWORD` | — | 8–72 ตัวอักษร — ใช้ตอนสร้างครั้งแรกเท่านั้น (เริ่มโปรแกรมใหม่ไม่รีเซ็ตรหัสผ่าน) |

## 6.3 รันในเครื่อง

```bash
cp .env.example .env          # แล้วแก้ค่า DB / JWT_SECRET
cd apps/backend
go run ./cmd/api
curl http://localhost:8080/healthz   # 200
```

### ผู้ใช้ลืมรหัสผ่าน

- พนักงาน: ผู้ดูแลบริษัทรีเซ็ตที่หน้าสมาชิก (ส่วน "รหัสผ่าน")
- owner / ผู้ดูแลระบบ หรือบัญชีที่เป็นสมาชิกหลายบริษัท: ผู้ดูแลเซิร์ฟเวอร์รันคำสั่งด้านล่าง (ใช้ `.env` เดียวกับ API) แล้วพิมพ์รหัสผ่านชั่วคราว
  (อ่านจาก stdin — ไม่อยู่ในประวัติคำสั่ง) ผู้ใช้ต้องเปลี่ยนรหัสผ่านเองหลังเข้าสู่ระบบ

```bash
cd apps/backend
go run ./cmd/api reset-password owner@example.com     # หรือ ./apexis-api reset-password ...
```

ลำดับการเริ่มโปรแกรม (`cmd/api/main.go`): โหลด config → เปิด DB → รัน migration ที่ยังไม่ได้รัน (§6.4)
→ สร้างทุก module → ผูก route / hook / รายงาน / สิทธิ์ → `ListenAndServe`
ปิดโปรแกรมด้วย SIGINT / SIGTERM แบบ graceful (รอ request ค้างได้ 10 วินาที)

HTTP server timeout: read header 10s, read 30s, write 30s, idle 120s
DB pool: max open 25, max idle 5, conn lifetime 30 นาที; log คิวรีที่ช้ากว่า 200ms

Frontend: Next.js (ดู [08-frontend.md §8.6](08-frontend.md)) — server ของ Next ส่งต่อ `/api/v1/*` ไป backend เอง
- dev: `npm run dev` (http://localhost:5173)
- production: `npm run build` ได้ `.next/standalone/` → รัน `node server.js`
  - คัดลอก `public/` ไปที่ `.next/standalone/public` และ `.next/static/` ไปที่ `.next/standalone/.next/static`
  - env: `APEXIS_API_URL` (ที่อยู่ backend จากมุมมองของ server Next — ไม่ต้องเปิด backend สู่ภายนอก), `PORT`, `HOSTNAME`
  - ต้องใช้ HTTPS — cookie `apexis_session` ตั้ง `Secure` เมื่อ `NODE_ENV=production` (`APEXIS_COOKIE_SECURE=false` ปิดได้ เมื่อเปิดผ่าน HTTP ในวง LAN)

> ถ้าเครื่องมีโปรแกรมอื่นใช้พอร์ต 8080 อยู่ (เช่น Docker / WSL) ให้ตั้ง `HTTP_ADDR=:18080` ที่ backend
> และ `APEXIS_API_URL=http://127.0.0.1:18080` ใน `apps/frontend/.env.local`

## 6.4 Migration

Versioned migration (`internal/platform/migrate`) — รายการอยู่ที่ `cmd/api/migrations.go`

| เรื่อง | กติกา |
|---|---|
| เวอร์ชัน | เวลา UTC ตอนเขียน `YYYYMMDDHHMMSS` + ชื่อ — ซ้ำ / รูปแบบผิด = เริ่มโปรแกรมไม่ได้ |
| ตาราง `schema_migrations` | `version`, `name`, `applied_at` — รันเฉพาะเวอร์ชันที่ยังไม่มี ตามลำดับเวอร์ชัน |
| ทรานแซกชัน | ขั้นละหนึ่งทรานแซกชัน: ล้ม = rollback ทั้งขั้น ไม่บันทึกเวอร์ชัน และหยุด (ขั้นถัดไปไม่รัน) |
| หลาย process | ถือ `pg_advisory_lock` ระหว่างรัน — เริ่มหลาย instance พร้อมกันได้ แต่ละขั้นรันครั้งเดียว |
| เวอร์ชันที่โค้ดไม่รู้จัก | (เช่นสลับ branch) log เตือน `database has schema migrations this build does not know` — ไม่หยุด |
| baseline `20261210000000` | schema ทั้งระบบ ณ วันเริ่มใช้: `Migrate` (GORM `AutoMigrate`) ของทุก module + แก้ข้อมูลเดิม + สิทธิ์ที่ย้าย module + trigger ของ audit — ทำซ้ำได้ |
| `20261211000000` ยอดยกมา | `Migrate` ของ ledger / inventory / finance + ตาราง audit — คอลัมน์ `ledger_journal_entries.is_opening` + unique index, CHECK ชนิดเอกสารสต็อกใหม่ (`opening`), ตารางยอดยกมาสำหรับกระทบยอดธนาคาร — ทำซ้ำได้ |
| ฐานข้อมูลเดิม (ก่อนมี `schema_migrations`) | เริ่มโปรแกรมครั้งแรก = รัน baseline หนึ่งครั้ง (ปรับให้ตรง model ล่าสุดเหมือนการเริ่มแบบเดิม — ข้อมูลอยู่ครบ) แล้วบันทึกเวอร์ชัน |
| แก้ schema หลัง baseline | **เพิ่มขั้นใหม่** ท้ายรายการ (ห้ามแก้ / ลบขั้นที่ merge แล้ว) และแก้ GORM model ให้ตรง — ฐานข้อมูลใหม่ได้ schema จาก model ใน baseline แล้วจึงรันขั้นนั้นต่อ ดังนั้นขั้นหลัง baseline ต้องรันซ้ำบน schema ที่มีของนั้นแล้วได้ (`ADD COLUMN IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, `DROP ... IF EXISTS`) |
| fork | ขั้นของบริษัทอยู่ใน `forkMigrations()` — ดู [09-extending.md §9.6](09-extending.md) |

คำสั่ง (ใน `apps/backend`):

```bash
go run ./cmd/api migrate          # รัน migration ที่รออยู่แล้วจบ (ก่อน deploy / เปิด server)
go run ./cmd/api migrate status   # applied / pending ทีละเวอร์ชัน
go run ./cmd/api                  # เริ่ม server (รัน migration ที่รอก่อนเสมอ)
```

> **ฐานข้อมูล dev ที่สร้างก่อนย้ายบริษัทมา organization (2026-11-11)** ยังมีตาราง `identity_companies`,
> `organization_company_profiles` และ FK จาก `identity_roles` / `identity_memberships` ไป `identity_companies`
> ซึ่ง AutoMigrate ไม่ลบให้ — FK เดิมจะทำให้สร้างบริษัทใหม่ไม่ได้ ให้ลบฐานข้อมูล dev แล้วสร้างใหม่
> (ยังไม่มีข้อมูล production จึงไม่ได้เขียน data migration)

## 6.5 Logging

- log ของแอปเป็น JSON (`log/slog`) ออก stdout
- GORM log ระดับ Warn (คิวรีช้า / error)
- domain event ของ identity ถูกเขียนลง log

## 6.6 Checklist ก่อนขึ้น production

- [x] Dockerfile / image สำหรับ backend + frontend, docker-compose (§6.7)
- [ ] CI: `go vet`, `go test`, integration test กับ Postgres
- [x] Versioned migration (§6.4)
- [ ] `DATABASE_SSLMODE=verify-full`, เก็บ `JWT_SECRET` ใน secret manager
- [ ] CORS (เมื่อมี frontend), rate limit ที่ `/auth/tokens`
- [ ] Audit log ของการแก้ข้อมูล
- [ ] Monitoring / metrics / tracing
- [ ] Backup & restore ของฐานข้อมูล (ตัวอย่างคำสั่งด้วย compose อยู่ใน §6.7)
- [ ] HTTPS (reverse proxy หน้า `web`)

## 6.7 Docker

ไฟล์: `apps/backend/Dockerfile` (Go → binary บน alpine), `apps/frontend/Dockerfile` (Next.js standalone บน node:24-alpine),
`docker-compose.yml` ที่ root (PostgreSQL 16 + `api` + `web`)

| service | image | เปิดสู่ภายนอก | หมายเหตุ |
|---|---|---|---|
| `db` | `postgres:16-alpine` | ไม่ | ข้อมูลอยู่ใน volume `db-data`; ชื่อผู้ใช้ / รหัสผ่าน / ชื่อฐานจาก `DATABASE_USER` / `DATABASE_PASSWORD` / `DATABASE_NAME` |
| `api` | `apexis-api:${APEXIS_VERSION}` | ไม่ | เริ่มหลัง `db` พร้อม, รัน migration ที่รอก่อนเปิด server, healthcheck `/healthz` |
| `web` | `apexis-web:${APEXIS_VERSION}` | `${WEB_PORT:-3000}` | เริ่มหลัง `api` พร้อม, ส่งต่อ `/api/v1/*` ไป `http://api:8080` |

ค่าอ่านจาก `.env` ที่ root (ไฟล์เดียวกับตอนรันในเครื่อง — compose ตั้ง `DATABASE_HOST=db` ให้เอง) เพิ่มเติม:

| ตัวแปร | ค่าเริ่มต้น | หมายเหตุ |
|---|---|---|
| `WEB_PORT` | `3000` | พอร์ตบนเครื่อง host ของหน้าเว็บ |
| `APEXIS_COOKIE_SECURE` | `true` | ต้องเปิดผ่าน HTTPS (หรือ `http://localhost`) — `false` เฉพาะทดสอบผ่าน HTTP ในวง LAN |
| `APEXIS_VERSION` | `latest` | tag ของ image ที่ build / ใช้ |

```bash
cp .env.example .env                       # แก้ DATABASE_* / JWT_SECRET / INITIAL_ADMIN_*
docker compose up -d --build               # build + เริ่มทั้งระบบ แล้วเปิด http://localhost:3000
docker compose ps                          # api / web ต้องเป็น healthy
docker compose logs -f api                 # log JSON ของ API
docker compose run --rm api migrate status
docker compose run --rm -it api reset-password owner@example.com

# อัปเดตเวอร์ชัน: ดึงโค้ดใหม่แล้ว build ซ้ำ — migration รันเองตอน api เริ่ม
git pull && docker compose up -d --build

# สำรอง / กู้คืนฐานข้อมูล
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"' > apexis-$(date +%F).dump
docker compose exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' < apexis-YYYY-MM-DD.dump
```

- HTTPS: วาง reverse proxy (เช่น Caddy / nginx / load balancer ของ cloud) หน้า `web` — ไม่ต้องเปิด `api` / `db`
- `docker compose down` เก็บข้อมูลไว้; `down -v` **ลบ volume ฐานข้อมูล**
