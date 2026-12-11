# 9. แตกระบบเป็นของบริษัท (fork) และเพิ่มฟังก์ชันเอง

เอกสารนี้สำหรับทีมที่นำ APEXIS ไปเป็นฐานของระบบเฉพาะบริษัท แล้วเพิ่ม module / หน้าจอของตัวเองโดยยังรับการแก้ไขจาก core ต่อได้

กติกาการเขียนโค้ดยังเป็นไปตาม [CLAUDE.md](../CLAUDE.md) และโครง module ตาม [02-architecture.md](02-architecture.md)

## 9.1 หลักการ

| หลัก | ทำอย่างไร |
|---|---|
| แยกโค้ดของบริษัทออกจาก core | module ใหม่อยู่ในโฟลเดอร์ของตัวเอง (`internal/modules/<module>`, `src/features/<module>`, `src/app/(app)/c/[companyId]/<app>`) — ไม่แก้ไฟล์ใน module ของ core |
| แตะไฟล์กลางเท่าที่ต้องเชื่อม | จุดเชื่อมมีไม่กี่ไฟล์ (§9.3, §9.4) — เพิ่มบรรทัดต่อท้ายรายการ ไม่แก้บรรทัดเดิม เพื่อให้ merge จาก core ชนน้อยที่สุด |
| อยากได้พฤติกรรมต่างจาก core | เสนอเป็นค่าตั้ง / hook ใน core ก่อน; ถ้าต้องแก้ใน fork ให้จดไว้ใน §9.7 ของ fork |
| ข้อมูลข้าม module | เรียกผ่าน interface ของ module ปลายทางเท่านั้น (เหมือน core — ดู 02-architecture §2.6) ห้าม JOIN ตารางของ module อื่น |

## 9.2 ตั้ง repo ของ fork

```bash
git clone <repo ของบริษัท> && cd <repo>
git remote add core <repo ของ APEXIS core>
git fetch core && git merge core/main      # รับการแก้ไขจาก core (ทำเป็นรอบ ๆ)
```

- ตั้งแบรนด์ (§9.5) และค่า `.env` (06-deployment §6.2) ของบริษัท
- ฐานข้อมูลใหม่: เริ่มโปรแกรมครั้งแรก = สร้าง schema ทั้งหมด (baseline) อัตโนมัติ
- ระบุเวอร์ชัน core ที่ใช้เป็นฐาน (tag `core-vX.Y.Z`) ใน README ของ fork — ตอน merge core รอบถัดไปดูการเปลี่ยนแปลงได้ด้วย `git log core-vX.Y.Z..core/main`
- ตั้งบริษัทและลงยอดยกมาของลูกค้าตาม [10-go-live.md](10-go-live.md)

## 9.3 เพิ่ม module ฝั่ง backend

ใช้ `internal/modules/assets` เป็นแม่แบบ (module ขนาดกลาง พึ่ง identity / organization / ledger / purchasing ผ่าน interface)

### 9.3.1 โครงของ module

```text
internal/modules/<module>/
├── module.go                 # New, RegisterRoutes, Permissions, Migrate, AuditTables, DocumentTypes, ProvisionCompany ...
├── domain/ application/ infrastructure/ presentation/   # ตาม CLAUDE.md §2
├── <module>_integration_test.go
└── inactive_integration_test.go   # บริษัท inactive = เขียนไม่ได้ (02-architecture §2.7)
```

`module.go` ประกาศ interface ของสิ่งที่ต้องการจาก module อื่น (`Identity`, `Organization`, `Ledger` ...) — `*identity.Module` ฯลฯ implement ให้เอง ไม่ต้อง import ชนิดภายในของ module นั้น

### 9.3.2 จุดเชื่อมใน `cmd/api`

| ไฟล์ / จุด | เพิ่มอะไร | หมายเหตุ |
|---|---|---|
| `migrations.go` → `forkMigrations()` | migration ของ module (§9.6) | สร้างตารางครั้งแรกด้วย `<module>.Migrate(tx)` แล้วติด audit: `audit.Migrate(tx, append(auditTables(), <module>.AuditTables())...)` |
| `migrations.go` → `auditTables()` | **ไม่ต้องแก้** ใน fork | เก็บรายการของ fork ไว้ใน migration ของตัวเอง (ข้อด้านบน) — ไฟล์นี้ core แก้บ่อย |
| `main.go` หลังสร้าง module ของ core | `m := <module>.New(db, identityModule, organizationModule, ...)`; `m.RegisterRoutes(mux)` | route ใต้ `/api/v1/companies/{companyID}/...` — module ห่อทุก route ด้วย `Authenticate` ของ interface `Identity` เอง |
| `main.go` → `OnCompanyCreated` | `organizationModule.OnCompanyCreated(m.ProvisionCompany)` | ค่าตั้งเริ่มต้นของบริษัทใหม่ — ทำงานในทรานแซกชันของการสร้างบริษัท |
| `main.go` → บริษัทที่มีอยู่แล้ว | `m.ProvisionExisting(ctx)` (ทำซ้ำได้) | บริษัทที่สร้างก่อนติดตั้ง module |
| `main.go` → `reportBooks` | `m.RegisterReports(reportBooks)` | รายงานของ module ผ่าน `GET /reports?book=<module>-...` (02-architecture §2.6.1) |
| `main.go` → `permissionCatalog` | เพิ่ม module ในรายการ `Permissions()` | สิทธิ์รูปแบบ `<module>.<resource>:<action>` — หน้าบทบาทแสดงตามนี้ |
| `New` ของ module | `org.RegisterDocumentTypes(DocumentTypes()...)` | ชนิดเอกสารที่ตั้งรูปแบบเลขที่ได้ (`<module>.<doc>`) |

### 9.3.3 สิ่งที่ module ต้องทำเอง

- **ทุกการเขียน** ผ่าน helper ที่อ่าน `organization.CompanySettings(ctx).Active` ในทรานแซกชันเดียวกัน (บริษัท inactive = 422) แล้วเพิ่ม `TestInactiveCompanyReadOnly`
- ลงบัญชีผ่าน `ledger` (interface `PostEntry` ฯลฯ) ในทรานแซกชันของ use case — ไม่เขียนตาราง ledger เอง
- ตารางใหม่ของบริษัทมี `company_id` + index ที่ขึ้นต้นด้วย `company_id`; ชื่อตารางขึ้นต้นด้วยชื่อ module (`<module>_...`) ไม่ชนกับ core
- ตารางที่ควรมีประวัติ ประกาศใน `AuditTables()` (`integration.AuditTable`)

### 9.3.4 แม่แบบเอกสารพิมพ์ของ module ใหม่

ชนิดแม่แบบ (`organization/domain/value_objects/template.go` → `TemplateDocTypes`) เป็นรายการของ core — fork ที่ต้องพิมพ์เอกสารใหม่ต้องเพิ่ม key ที่นั่น (แก้ไฟล์ core หนึ่งบรรทัด — จดไว้ใน §9.7) และฝั่งหน้าเว็บที่ `features/print-templates/types.ts` (`TEMPLATE_DOC_TYPES`) + `catalog.ts` (ข้อมูลตัวอย่าง) + ชื่อใน `texts.printTemplates.docTypes`

## 9.4 เพิ่มแอปฝั่งหน้าเว็บ

| ไฟล์ | เพิ่มอะไร |
|---|---|
| `src/config/locales/th.ts` → `apps.<key>` | `{ name, menu: { <path>: 'ชื่อเมนู' } }` — `AppKey` มาจาก key ของ `texts.apps` |
| `src/config/locales/th.ts` → `<module>` | ข้อความทุกหน้าของแอป (ห้ามเขียนข้อความในคอมโพเนนต์) |
| `src/config/apps.ts` → `apps` | `{ key, icon, tone: 'bg-app-<key>', menu: [{ path, permission }] }` — เมนูแสดงตามสิทธิ์, `businessTypes` จำกัดประเภทธุรกิจได้ |
| `src/styles/app.css` | `--color-app-<key>` สีไอคอนของแอป |
| `src/app/(app)/c/[companyId]/<key>/` | `layout.tsx` (`AppShell` + `appMetadata('<key>')`), `page.tsx` (`redirectToFirstMenu`), `[...rest]/page.tsx` (`ComingSoon`), แล้วหน้าละโฟลเดอร์ + `loading.tsx` — ดูแม่แบบที่ `hr/` |
| `src/features/<module>/` | หน้า (server) + ฟอร์ม (client) + `types.ts` (path ของ API, สิทธิ์) + test |
| `src/features/users/roleTemplates.ts` | (ถ้าต้องการ) บทบาทสำเร็จรูปของแอปใหม่ — `<module>.*:*` |

หน้าเว็บเรียก backend ผ่าน `/api/v1/...` (Next ส่งต่อพร้อม token) — ไม่ต้องตั้ง route ฝั่ง Next เพิ่ม

## 9.5 แบรนด์

แก้ที่ `apps/frontend/src/config/brand.ts` ที่เดียว:

| ค่า | ใช้ที่ |
|---|---|
| `name` | ชื่อในหัวแท็บเบราว์เซอร์, alt ของโลโก้, ลิขสิทธิ์ท้ายหน้า, ข้อความ alt ของภาพหน้า login |
| `key` (a–z 0–9) | cookie `{key}_session` / `{key}_company`, ชื่อแท็บของแอป `{key}-{companyId}-{app}`, sessionStorage / event ของ toast — เปลี่ยนแล้วผู้ใช้ต้องเข้าสู่ระบบใหม่ |
| `logo`, `loginHero`, `icons` | ไฟล์ใน `public/` (โลโก้แนวนอน, ภาพหน้า login, favicon, apple-touch-icon) + ขนาดจริงของไฟล์ |

- test `config/brand.server.test.ts` กันชื่อแบรนด์ถูกเขียนตายใน string ของโค้ด (เขียน `'apexis-...'` ที่อื่น = test ล้ม)
- ชื่อที่ **ไม่ใช่** แบรนด์ (เปลี่ยนหรือไม่ก็ได้): env `APEXIS_API_URL` ของ Next, ค่า `apexis.user_id` ใน transaction ของฐานข้อมูล (ภายใน audit), ชื่อ Go module `apexis/backend`

## 9.6 Migration ของ fork

schema ใช้ versioned migration (`internal/platform/migrate`, ตาราง `schema_migrations`) — ดูกติกาเต็มที่ [06-deployment.md §6.4](06-deployment.md)

```go
// cmd/api/migrations.go
func forkMigrations() []migrate.Migration {
	return []migrate.Migration{
		{Version: "20270115093000", Name: "warranty: tables", Up: func(tx *gorm.DB) error {
			if err := warranty.Migrate(tx); err != nil {
				return err
			}
			return audit.Migrate(tx, append(auditTables(), warranty.AuditTables())...)
		}},
		{Version: "20270201140000", Name: "warranty: claim channel", Up: func(tx *gorm.DB) error {
			return tx.Exec(`ALTER TABLE warranty_claims ADD COLUMN IF NOT EXISTS channel varchar(20) NOT NULL DEFAULT 'web'`).Error
		}},
	}
}
```

- เวอร์ชัน = เวลา UTC ตอนเขียน (`YYYYMMDDHHMMSS`) — ไม่ชนกับ core และเรียงตามเวลาจริงเมื่อ merge core เข้ามา
- ขั้นที่ merge แล้ว **ห้ามแก้ / ลบ / เปลี่ยนเวอร์ชัน** — แก้ schema = เพิ่มขั้นใหม่
- ขั้นของ core ที่ใหม่กว่าจะรันหลังของ fork ที่เก่ากว่าโดยอัตโนมัติ (ตามเวอร์ชัน) — ขั้นของ fork อย่าแก้ตารางของ core
- `go run ./cmd/api migrate status` ดูว่ารันอะไรแล้ว / อะไรรอ; `go run ./cmd/api migrate` รันแล้วจบ (ใช้ตอน deploy ก่อนเปิด server)

## 9.7 จุดที่ fork ต้องแก้ไฟล์ของ core (จดไว้ให้ครบ)

ทุกครั้งที่ merge จาก core ตรวจไฟล์เหล่านี้ก่อน — ส่วนอื่นของ fork ควรอยู่ในโฟลเดอร์ของตัวเองทั้งหมด

| ไฟล์ | ชนิดการแก้ |
|---|---|
| `apps/backend/cmd/api/main.go` | ต่อท้าย: สร้าง module, route, hook, รายงาน, สิทธิ์ |
| `apps/backend/cmd/api/migrations.go` | เฉพาะ `forkMigrations()` |
| `apps/frontend/src/config/apps.ts`, `locales/th.ts`, `styles/app.css` | ต่อท้ายรายการแอป / ข้อความ / สี |
| `apps/frontend/src/config/brand.ts` + `public/brand/*` | แบรนด์ของบริษัท |
| (ถ้ามี) `organization/.../template.go`, `features/print-templates/*` | ชนิดแม่แบบเอกสารพิมพ์ใหม่ |

## 9.8 ตรวจก่อนส่งงาน

- backend: `go vet ./...` และ `go test -p 1 ./...` พร้อม `IDENTITY_TEST_DSN` (ฐานข้อมูลทดสอบ — ไม่ใช่ฐาน dev; 05-testing)
- frontend: `npx tsc --noEmit -p .` และ `npx vitest run` (ใน `apps/frontend`)
- checklist ของ CLAUDE.md §32 (ทรานแซกชัน, N+1, สิทธิ์, error ไม่หลุดรายละเอียดฐานข้อมูล)
