# 2. Architecture

## 2.1 รูปแบบโดยรวม

- **Modular monolith** — โปรแกรมเดียว (`cmd/api`), แบ่งเป็น module ตาม bounded context
- **Hexagonal architecture** ภายในแต่ละ module (ตาม [CLAUDE.md](../CLAUDE.md) §2)
- Go 1.26 + `net/http` ServeMux (pattern แบบ `"GET /path/{id}"`) — ไม่ใช้ web framework
- GORM + PostgreSQL (driver pgx)

```text
cmd/api/main.go
   │  โหลด config → เปิด DB → versioned migration (migrations.go) → สร้าง module → ผูก route
   ▼
┌──────────────────────────── internal/modules ─────────────────────────────┐
│  identity              organization                   ledger              │
│  (users, roles,  ◄──── (companies = tenant, branch, ◄── (accounts,        │
│   memberships,  facade  BU, dept, cost center,  facade journals,         │
│   JWT)          ◄────── project site, fiscal year)      entries, reports) │
│                 └──────────────── facade ──────────────────┘              │
└────────────────────────────────────┬──────────────────────────────────────┘
                               ▼
            internal/platform (config, database, httpx, listing)
```

## 2.2 Layer ภายใน module

```text
internal/modules/{module}/
├── domain/                  # กฎธุรกิจล้วน — ไม่ import GORM / HTTP
│   ├── entities/            # aggregate + invariant
│   ├── value_objects/       # ID แบบมี type, Code, Email, Status, Permission ...
│   ├── services/            # domain service (เช่น ResolveAccess, EnsureNoCycle)
│   └── errors/              # package domainerrors (import ด้วย alias "domain")
├── application/
│   ├── ports/               # TransactionManager, Authorizer, TokenService ...
│   │   └── repositories/    # interface ของ repository (สิ่งที่ use case ต้องการ)
│   ├── dto/                 # input / output / filter ของ use case
│   └── usecases/            # workflow + ขอบเขต transaction + ตรวจสิทธิ์
├── infrastructure/
│   ├── persistence/gorm/
│   │   ├── models/          # รูปร่างตาราง (แยกจาก entity)
│   │   ├── repositories/    # implement port ด้วย GORM
│   │   ├── mapper.go        # model ⇄ entity / read model
│   │   └── transaction.go   # TransactionManager
│   └── services/            # adapter อื่น (bcrypt, JWT, event publisher, adapter ไป identity)
├── presentation/http/
│   ├── handlers/            # แปลง HTTP ⇄ use case, map error → status code
│   ├── requests/            # JSON body + URL query parser (validation ระดับ presentation)
│   ├── responses/           # response DTO
│   └── routes.go
└── module.go                # ประกอบ dependency + public API ของ module
```

ทิศทาง dependency: `presentation → application → domain`, `infrastructure → application ports`
GORM มีอยู่เฉพาะใน `infrastructure/` และ `platform/database`

## 2.3 Platform (ใช้ร่วมทุก module)

| Package | หน้าที่ |
|---|---|
| `platform/config` | อ่าน `.env` (ไม่ทับ env ที่ตั้งไว้แล้ว) และ env → `Config` |
| `platform/database` | เปิด Postgres (pool 25/5, UTC, `TranslateError`), transaction ผ่าน `ctx`, `LikeContains`, ตรวจ unique/FK violation, `OrderBy`, `FetchPage` |
| `platform/httpx` | decode JSON, envelope `{data}` / `{data, meta}` / `{error}`, `ErrorMapper` (domain error → HTTP status) |
| `platform/listing` | parse URL query: `page`, `page_size`, `sort`, `q`, list, optional, bool, date, date range |

## 2.4 Transaction

```text
Handler ─► UseCase ─► TransactionManager.WithinTransaction(ctx, fn)
                          │  BEGIN — เก็บ *gorm.DB (tx) ไว้ใน ctx
                          ▼
              fn(txCtx): ตรวจสิทธิ์ → load → domain rule → repo.Create/Update ...
                          │  ทุก repository ดึง tx จาก ctx (database.Conn / TxConn)
                          ▼
                     COMMIT  หรือ ROLLBACK เมื่อมี error
```

- เปิด transaction ที่ use case เท่านั้น — repository ไม่เปิดเอง
- key ของ transaction อยู่ใน `platform/database` ⇒ repository ต่าง module เข้าร่วม transaction เดียวกันได้
- `WithinTransaction` ซ้อนกันได้ (เข้าร่วม transaction เดิม)
- repository ที่เขียนหลายตาราง เรียก `database.TxConn(ctx)` ซึ่ง error ถ้าไม่มี transaction (กันลืม)
- งานที่ใช้ CPU นาน (bcrypt hash) ทำ **ก่อน** เปิด transaction
- GET ไม่เปิด transaction ยกเว้นจำเป็น
- การปิด/เปิดงวดบัญชีใช้ `SELECT ... FOR UPDATE` ล็อกปีบัญชี เพื่อให้ลำดับการปิดงวดถูกต้องเมื่อมีคำขอพร้อมกัน

## 2.5 Authentication & Authorization

1. `POST /auth/tokens` ออก JWT (HS256, `JWT_SECRET` ≥ 32 ตัว, อายุ `JWT_TTL`)
2. Middleware `Authenticate` ตรวจ `Authorization: Bearer <token>` แล้วใส่ user ID ใน `ctx`
3. Use case ตรวจสิทธิ์ทุกครั้ง:
   - `AccessRepository.FindAccessFacts` ดึง user / membership / role / permission ใน **คิวรี JOIN เดียว**
   - `services.ResolveAccess` (pure function) ตัดสินผล
   - ฝั่งเขียน ตรวจสิทธิ์ **ใน transaction เดียวกับการแก้ข้อมูล**

## 2.6 การคุยข้าม module

แบ่งหน้าที่:
- **organization** เป็นเจ้าของบริษัท (tenant): รหัส, ชื่อ, ข้อมูลนิติบุคคล, สถานะ
- **identity** เป็นเจ้าของ "ใครเข้าบริษัทไหนได้ด้วยสิทธิ์อะไร" โดยรู้จักแค่ `company_id`

organization ไม่ import โค้ดภายในของ identity — พึ่งพาผ่าน interface ที่ประกาศเอง (`organization.Identity`)
ซึ่ง `*identity.Module` implement:

```go
type Identity interface {
    Authenticate(next http.Handler) http.Handler
    CurrentUserID(ctx context.Context) (uuid.UUID, bool)
    Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
    ProvisionCompanyOwner(ctx context.Context, companyID, ownerID uuid.UUID) (bool, error)
    MemberCompanyIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}
```

- `Authorize` / `ProvisionCompanyOwner` คืน `(false, nil)` เมื่อถูกปฏิเสธ (ไม่มีสิทธิ์ / ผู้ใช้หรือสมาชิกไม่ active) และคืน error เฉพาะเมื่อระบบผิดพลาด
- organization แปลงผลเป็น type / error ของตัวเองใน `infrastructure/services/identity.go`
- ไม่มี FK ข้าม module (ดู [03-database.md](03-database.md))

การสร้างบริษัท — transaction เดียวข้าม module:

```text
POST /companies
  organization.CompanyUseCases.Create
    BEGIN
      INSERT organization_companies
      identity.ProvisionCompanyOwner  → INSERT identity_roles (owner, "*") + identity_memberships
    COMMIT   (ขั้นใดล้มเหลว → ROLLBACK ทั้งหมด — มี integration test ยืนยัน)
```

### ledger → organization

ledger พึ่งพา organization ผ่าน interface `ledger.Organization` (`*organization.Module` implement) — organization ไม่ตรวจสิทธิ์ในส่วนนี้ (ledger ตรวจของตัวเองแล้ว):

```go
type Organization interface {
    CompanySettings(ctx, companyID uuid.UUID) (active bool, amountDecimals, quantityDecimals int, err error)
    FiscalPeriodAt(ctx, companyID uuid.UUID, date time.Time) (periodID uuid.UUID, fiscalYear int, yearStart time.Time, open bool, err error)
    MissingDimensions(ctx, companyID uuid.UUID, branches, departments, costCenters, projectSites []uuid.UUID) ([]string, error)
}
```

การผ่านรายการ — transaction เดียว:

```text
PATCH /journal-entries/{id} {"status":"posted"}
  BEGIN
    identity.Authorize(ledger.entry:post)          ← สิทธิ์
    organization.CompanySettings                    ← บริษัทต้อง active + จำนวนทศนิยมของเงิน
    SELECT entry ... FOR UPDATE                      ← กันผ่านรายการซ้อน
    journal / accounts (IN) / MissingDimensions      ← query ละ 1 ครั้ง ไม่ว่ากี่บรรทัด
    organization.FiscalPeriodAt ... FOR SHARE OF p   ← งวดต้องเปิด; การปิดงวดพร้อมกันต้องรอจน commit
    INSERT ledger_journal_sequences ... ON CONFLICT DO UPDATE ... RETURNING   ← เลขที่ถัดไป (lock แถวลำดับ)
    UPDATE entry SET status = 'posted', entry_no, ...
  COMMIT  (rollback = เลขที่ไม่ถูกใช้ จึงไม่ขาดตอน — มี test ผ่านรายการพร้อมกัน 10 ใบ)
```

### inventory → organization (และ FIFO)

inventory ใช้ public API เดียวกับ ledger (`CompanySettings`, `FiscalPeriodAt`, `MissingDimensions` สำหรับสาขาของคลัง)

การผ่านเอกสารสต็อก — transaction เดียว:

```text
BEGIN
  identity.Authorize / organization.CompanySettings   ← สิทธิ์, บริษัท active, จำนวนทศนิยม
  SELECT document ... FOR UPDATE
  คลัง (IN) / สินค้า (IN)                               ← query ละ 1 ครั้ง
  organization.FiscalPeriodAt ... FOR SHARE            ← งวดต้องเปิด
  SELECT inventory_layers WHERE (item, warehouse) IN (...) AND layer_date <= วันที่เอกสาร
         ORDER BY item, warehouse, layer_date, id FOR UPDATE      ← ลำดับ lock คงที่ กัน deadlock
  services.PlanPosting (pure function)                  ← FIFO / ห้ามติดลบ คำนวณใน domain
  UPDATE layers FROM (VALUES ...) ; INSERT layers / movements / allocations (batch)
  INSERT inventory_sequences ... ON CONFLICT DO UPDATE ... RETURNING   ← เลขที่
COMMIT
```

- FIFO และการยกเลิก (`PlanPosting`, `PlanCancel`) เป็น pure function ใน `domain/services` จึงทดสอบได้โดยไม่ต้องมีฐานข้อมูล
- `inventory_movements` คือที่มาของยอดคงเหลือ / stock card; `inventory_layers` คือชั้นต้นทุนที่ยังเหลือ; `inventory_allocations` บันทึกว่าการเคลื่อนไหวขาออกตัดชั้นไหน (ใช้คืนชั้นตอนยกเลิก)
- inventory → ledger: ตรวจบัญชี / สมุดรายวันในค่าตั้ง, อ่านยอดบัญชี และลงรายการปรับปรุงสินค้าคงเหลือสิ้นงวด (periodic)

### สัญญากลาง (`platform/integration`)

module ที่ให้บริการ module อื่นมี public API บน `*Module` ที่รับ / คืนเฉพาะ uuid, primitive และ type ใน `platform/integration`:

| ผู้ให้บริการ | public API | ผู้ใช้ |
|---|---|---|
| organization | `CompanySettings`, `FiscalPeriodAt`, `FiscalPeriodRange`, `MissingDimensions`, `RegisterDocumentTypes`, `DocumentFormat` | ทุก module |
| ledger | `PostEntry`, `ReverseEntry`, `InvalidPostingAccounts`, `JournalUsable`, `AccountBalances` | inventory, purchasing |
| inventory | `PurchaseItems`, `PurchaseContext` (ระบบบัญชีของปี + บัญชีของสินค้า, lock ค่าตั้ง FOR SHARE), `PostReceipt`, `CancelDocument` | purchasing |
| sales | `SettleReceivables`, `UnsettleReceivables`, `OpenReceivables` (ตัดยอด / คืนยอดใบแจ้งหนี้ขาย + บัญชีลูกหนี้ + ลูกค้า ณ วันเอกสาร) | finance |
| purchasing | `SettlePayables`, `UnsettlePayables`, `OpenPayables` (ตัดยอด / คืนยอดใบแจ้งหนี้ซื้อ + บัญชีเจ้าหนี้ + ผู้ขาย ณ วันเอกสาร) | finance |
| inventory (ขาย) | `SalesItems`, `SalesContext` (บัญชีรายได้ / สินค้าคงเหลือ + ระบบบัญชี), `PostIssue` (ใบเบิก FIFO ห้ามติดลบ, คืนต้นทุนต่อบรรทัด), `CancelDocument` | sales |

- ไม่ตรวจสิทธิ์ของผู้ให้บริการ (ผู้เรียกตรวจสิทธิ์ของเอกสารตัวเองแล้ว) แต่บังคับกฎธุรกิจครบ และเข้าร่วม transaction ใน ctx ของผู้เรียก
- error กฎธุรกิจถูกห่อเป็น `integration.ErrRejected` (ข้อความเดิม) — ผู้เรียกแปลงเป็น 422 พร้อมรายละเอียด
- ข้อมูลแสดงผลของ module อื่น (เช่น รหัส / ชื่อสินค้าในเอกสารจัดซื้อ) เติมผ่าน public API 1 ครั้งต่อ request — ไม่ JOIN ตารางข้าม module

### purchasing → inventory + ledger

รับสินค้า — transaction เดียวข้าม 3 module:

```text
POST /goods-receipts
  BEGIN
    identity.Authorize(purchasing.receipt:post) / organization.CompanySettings
    SELECT purchasing_orders ... FOR UPDATE                    ← กันรับเกินเมื่อรับพร้อมกัน
    ตรวจจำนวน (domain) / organization.FiscalPeriodAt           ← งวดต้องเปิด
    inventory.PurchaseContext                                  ← ระบบบัญชีของปี + บัญชีของสินค้า (1 query)
    INSERT purchasing_sequences ... RETURNING                  ← RC{ปี}-000001
    inventory.PostReceipt                                      ← ใบรับเข้า + ชั้นต้นทุน FIFO
    ledger.PostEntry  Dr สินค้าคงเหลือ / ซื้อ  Cr GR/IR
    INSERT purchasing_receipts (+ lines) ; UPDATE purchasing_order_lines FROM (VALUES ...)
  COMMIT  (ล้มที่จุดใด = rollback ทั้งใบรับเข้าคลังและรายการบัญชี)
```

ใบแจ้งหนี้ทำแบบเดียวกัน (ไม่มีขั้น inventory): Dr GR/IR ± ผลต่างราคา + Dr ภาษีซื้อ / Cr เจ้าหนี้

จ่ายเงิน (finance เป็นเจ้าของเงินเข้า-ออกทั้งหมด — ตัดสินใจ 2026-11-23):

```text
POST /payments {kind: supplier}
  BEGIN
    finance: สิทธิ์ + บริษัท active, ค่าตั้งการเงิน, ทะเบียนเงิน (IN), ประเภทภาษี (IN)   ← query ละ 1 ครั้ง
    organization.FiscalPeriodAt / DocumentFormat + ลำดับเลข                           ← PV ตามรูปแบบที่ตั้ง
    purchasing.SettlePayables                                                         ← lock ใบแจ้งหนี้ FOR UPDATE (เรียง id),
                                                                                         ตรวจยอดค้าง, บันทึก paid + purchasing_invoice_settlements
    ภาษีหัก ณ ที่จ่ายจากยอดก่อน VAT ตามสัดส่วน (Net / Gross ที่ purchasing ส่งกลับ)
    ledger.PostEntry  Dr เจ้าหนี้  Cr เงินสด / ธนาคาร  Cr ภาษีหัก ณ ที่จ่ายค้างจ่าย
    INSERT finance_payments (+ lines, methods — ผู้ขาย ณ วันจ่ายเก็บติดเอกสาร)
  COMMIT
```

- sales / purchasing เก็บประวัติการตัดยอดเอง (`*_invoice_settlements`: วันที่ + เลขที่เอกสารการเงิน) — อายุลูกหนี้ / เจ้าหนี้ ณ วันที่ จึงไม่ต้อง JOIN ตารางของ finance
- ทิศการพึ่งพา: finance → sales / purchasing (ไม่มีทางกลับ)

### เลขที่เอกสาร (`platform/numbering`)

- `platform/numbering` คือ engine แบบ pure: ตรวจรูปแบบ, สร้างเลขที่ (`Render`) และคีย์ช่วงนับ (`PeriodKey` เช่น `F2026`, `Y2026M03`)
- organization เก็บรูปแบบต่อบริษัท × ชนิดเอกสาร (`organization_document_numberings`) และทะเบียนชนิดเอกสาร — module ลงทะเบียนตอน `New` (`inventory.*`, `purchasing.*`)
- module เจ้าของเอกสารออกเลขเอง ในตาราง `<module>_number_sequences` ต่อ (ชนิดเอกสาร, คีย์ช่วงนับ) ด้วย `INSERT ... ON CONFLICT DO UPDATE ... RETURNING` (lock แถวลำดับจน commit = ไม่ซ้ำ / ไม่ขาดตอน)
- ledger ใช้ engine เดียวกันแต่รูปแบบอยู่ที่สมุดรายวัน (`number_template`, prefix = รหัสสมุด)
- เปลี่ยนรูปแบบจนเลขชนกับเลขเดิม → UNIQUE ของเลขที่ปฏิเสธ (409 `document number is already used`)

### sales → inventory + ledger

ใบส่งของ / ใบกำกับภาษี (รวมใบ) — transaction เดียว:

```text
POST /sales-invoices {"with_delivery": true}
  BEGIN
    SELECT sales_orders ... FOR UPDATE                     ← กันส่ง / ออกบิลเกินเมื่อทำพร้อมกัน
    ตรวจจำนวน (domain) / งวดเปิด / inventory.SalesContext  ← ระบบบัญชี + บัญชีรายได้ / สินค้าคงเหลือ
    เลขที่ IV ตามรูปแบบ
    inventory.PostIssue                                    ← ตัดชั้นต้นทุน FIFO (lock ชั้น, ห้ามติดลบ) คืนต้นทุนต่อบรรทัด
    ledger.PostEntry  Dr ลูกหนี้ / Cr รายได้ + ภาษีขาย ; Dr ต้นทุนขาย / Cr สินค้าคงเหลือ (รายการเดียว)
    INSERT sales_invoices (+ lines) ; UPDATE sales_order_lines (ส่งแล้ว / ออกบิลแล้ว)
  COMMIT
```

เตือนวงเงินเครดิต: ตอนอนุมัติใบสั่งขาย คำนวณยอดค้างด้วย 1 query (ลูกหนี้คงค้าง + ใบสั่งขายที่ยังไม่ออกบิล) — ไม่ห้าม แต่ตอบ `warnings`

### รายการบัญชี: 1 ผังบัญชี = 1 บรรทัด

ทุกเอกสารที่ลงบัญชี (ใบรับสินค้า, ใบแจ้งหนี้, ใบจ่าย, ปรับปรุงสิ้นงวด) สร้างบรรทัดผ่านตัวรวมยอด (`services.Journal` / `PlanClosing`) ที่รวมยอดสุทธิต่อบัญชีก่อนส่งให้ ledger — บัญชีที่ยอดสุทธิเป็นศูนย์ไม่ถูกส่ง

## 2.6.1 รายงานรวม (`platform/reports`)

- endpoint เดียวของทั้งระบบ: `GET /api/v1/companies/{companyID}/reports?book=...`
- แต่ละ module ลงทะเบียน book ของตัวเอง (`RegisterReports`):
  - ledger: `trial-balance`, `balance-sheet`, `income-statement`, `general-ledger`
  - inventory: `stock-on-hand`, `stock-card`
  - purchasing: `outstanding-purchase-orders`, `ap-aging`, `withholding-tax`
  - sales: `outstanding-sales-orders`, `ar-aging`, `output-vat`, `withholding-tax-received`
- registry ส่งต่อตาม `book`; book ไม่รู้จัก = 400 พร้อมรายชื่อ book ทั้งหมด; ชื่อซ้ำข้าม module = panic ตอนเริ่มโปรแกรม
- `main.go` mount registry พร้อม `Authenticate`; แต่ละ handler ตรวจสิทธิ์ของ module ตัวเอง

## 2.6.2 ตัวเลข (`platform/numeric`)

- จำนวนเงิน / จำนวนสินค้าใช้ `shopspring/decimal` (ฐาน 10) — ไม่ใช้ float
- ฐานข้อมูลเก็บ `NUMERIC(24,6)` (จำนวนเต็ม 18 หลัก, ทศนิยม 6 ตำแหน่ง)
- จำนวนทศนิยมที่ยอมรับมาจากบริษัท (`amount_decimals`, `quantity_decimals`) — อ่านพร้อมสถานะบริษัทใน query เดียวตอนเขียน
- JSON ส่งเป็นข้อความทศนิยมตามค่าจริง เช่น `"1200"`, `"30000.5"` — frontend จัดรูปแบบตามทศนิยมของบริษัท

## 2.7 บริษัท inactive

- identity ไม่ตรวจสถานะบริษัท
- organization บังคับใน `base.write`: ทุกการเขียนข้อมูลของบริษัท อ่าน `status` ของบริษัทใน transaction เดียวกัน ถ้า `inactive` → `422 company is inactive (read-only)`
- การอ่านไม่ถูกกระทบ; `PUT /companies/{id}` ไม่ผ่านกฎนี้เพื่อให้เปิดใช้งานกลับได้
- ทุก module ธุรกิจ (ledger, inventory, purchasing, sales, finance + เงินสดย่อย, hr, manufacturing, assets) บังคับกฎเดียวกันใน helper การเขียนของตัวเอง (`write` / `writeWith`; ledger รวม `systemWrite` ที่ module อื่นเรียก) ผ่าน `organization.CompanySettings(ctx).Active` ใน transaction ของการเขียน — module ที่จะสร้างต่อไปต้องทำแบบเดียวกัน
- ทุก module มี integration test `TestInactiveCompanyReadOnly` (เขียน 422 / อ่าน 200 / เปิดกลับแล้วเขียนได้)

## 2.7.1 Audit log (`modules/audit`)

ประวัติการเปลี่ยนแปลงบันทึกด้วย **trigger ของ PostgreSQL** (`audit_row()`, AFTER INSERT / UPDATE / DELETE FOR EACH ROW) บนตารางที่แต่ละ module ประกาศใน `AuditTables()` (`integration.AuditTable`: แถวหลัก / ค่าตั้งต่อบริษัท / ตารางลูกของเอกสาร)

- ผู้ใช้: middleware `Authenticate` ใส่ผู้ใช้ลง ctx (`platform/actor`) → `database.WithinTransaction` เรียก `set_config('apexis.user_id', …, true)` ครั้งเดียวต่อทรานแซกชัน → trigger อ่านด้วย `current_setting`
- ทรานแซกชันเดียวกับการเขียนเสมอ (trigger เป็นส่วนหนึ่งของคำสั่งเขียน) และครอบคลุม SQL ที่เขียนเองด้วย `Exec`
- baseline migration (`cmd/api/migrations.go`) เรียก `audit.Migrate(tx, <AuditTables ของทุก module>)` หลัง migrate ทุก module (module ใหม่: migration ของตัวเองเรียกซ้ำพร้อมตารางของตัวเอง): สร้างตาราง + ฟังก์ชัน, ตรวจว่าตาราง / คอลัมน์ที่ประกาศมีจริง (ไม่มี = เริ่มโปรแกรมไม่ได้), `CREATE OR REPLACE TRIGGER` (ทำซ้ำได้)
- การอ่าน: `audit` เป็น module ปกติ (hexagonal) — repository อ่าน `audit_logs`, `domain/services.Merge` รวมแถวของทรานแซกชันเดียวกันเป็นเหตุการณ์, ชื่อผู้ใช้จาก identity (`MemberNames`)

**ข้อเบี่ยงเบนจาก CLAUDE.md (ตั้งใจ):** สเปกวาง "Create Audit" เป็นขั้นหนึ่งใน use case ผ่าน repository — ที่นี่ใช้ trigger แทน เพราะ (1) ทุก module ได้ audit ครบด้วยกลไกเดียว ไม่ต้องแก้ use case หลายร้อยตัวและไม่มีการเขียนที่หลุด, (2) อยู่ในทรานแซกชันเดียวกันโดยโครงสร้าง, (3) ไม่เพิ่ม round trip ต่อแถว; ราคาคือตรรกะบันทึกอยู่ใน SQL (`infrastructure/persistence/gorm/install.go`) และบันทึกในระดับแถว — การตีความเป็นเหตุการณ์ทำตอนอ่าน

## 2.8 Domain events

identity ประกาศ event (`UserRegistered`, `MemberAdded`, `MemberRolesChanged` ฯลฯ) ใน `domain/events` และ publish **หลัง commit**
ตอนนี้ adapter คือ `LogEventPublisher` (เขียน log อย่างเดียว) — ยังไม่มี consumer
organization ยังไม่มี event (เช่น "บริษัทถูกสร้าง")
