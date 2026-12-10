# 4. API

Base URL: `/api/v1` — JSON เท่านั้น, ทุก endpoint (ยกเว้นสมัคร / ล็อกอิน / `GET /healthz`) ต้องส่ง

```http
Authorization: Bearer <access_token>
```

## 4.1 ข้อตกลง REST

| Method | ใช้กับ | Status เมื่อสำเร็จ |
|---|---|---|
| `GET` | อ่าน / ค้นหา (ค้นหาผ่าน URL query เท่านั้น — ไม่มี `POST /search`) | 200 |
| `POST` | สร้าง resource ใหม่ใน collection | 201 |
| `PUT` | แทนที่ข้อมูลทั้งก้อน | 200 (ยกเว้น `PUT /me/password` → 204) |
| `PATCH` | แก้บางส่วน (ตอนนี้ใช้เปลี่ยน status) | 200 |
| `DELETE` | ลบ | 204 |

path เป็นคำนามพหูพจน์ kebab-case (`/business-units`), ไม่มีคำกริยาใน path

## 4.2 การค้นหาผ่าน URL query

frontend ใช้ query string ของหน้าเป็น state ของการค้นหา แล้วส่งต่อให้ API ตรงๆ — กด Back / refresh / bookmark แล้วได้ผลเดิม

```text
หน้า frontend:  /organization/departments?q=acc&status=active&sort=-name&page=2
เรียก API:      GET /api/v1/companies/{id}/departments?q=acc&status=active&sort=-name&page=2
```

| Parameter | ความหมาย | ตัวอย่าง |
|---|---|---|
| `q` | คำค้น (contains, ไม่สนตัวพิมพ์) ใน code / name | `q=bkk` |
| `status` | หลายค่าคั่นด้วย `,` | `status=active,inactive` |
| `sort` | หลาย key คั่นด้วย `,`, นำหน้า `-` = มากไปน้อย, ใช้ได้เฉพาะ key ที่กำหนด | `sort=-start_date,code` |
| `page` | เริ่มที่ 1 | `page=2` |
| `page_size` | ค่าเริ่มต้น 20, สูงสุด 100 | `page_size=50` |
| วันที่ | `YYYY-MM-DD` (ค.ศ.) | `start_date=2026-12-19&end_date=2026-12-31` |

- parameter ที่ไม่รู้จัก → ไม่สนใจ
- ค่าผิดรูปแบบของ parameter ที่รู้จัก → `400` พร้อม `error.code = "invalid_query_parameter"`

## 4.3 รูปแบบ response

```json
// รายการเดียว
{ "data": { "id": "…", "code": "HQ", "name": "สำนักงานใหญ่" } }

// รายการ
{ "data": [ … ], "meta": { "page": 1, "page_size": 20, "total": 57 } }

// error
{ "error": { "code": "code_already_exists", "message": "code already exists" } }
```

| Status | ความหมาย |
|---|---|
| 400 | JSON / query / ค่า field ไม่ถูกต้อง |
| 401 | ไม่มี token, token ผิด / หมดอายุ, ล็อกอินผิด |
| 403 | ไม่มีสิทธิ์, ไม่ใช่สมาชิกของบริษัท หรือผู้ใช้ / สมาชิกไม่ active |
| 404 | ไม่พบ (รวมถึงข้อมูลของบริษัทอื่น) |
| 409 | ซ้ำ, ยังถูกใช้งานอยู่, ช่วงปีบัญชีซ้อน |
| 422 | ผิดกฎธุรกิจ (บริษัท inactive, วนลูปลำดับชั้น, สำนักงานใหญ่, ลำดับปิดงวด, system role ...) |
| 500 | ข้อผิดพลาดภายใน — ไม่ส่งรายละเอียด SQL / ระบบให้ client |

## 4.4 Endpoint — identity

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| POST | `/users` | public | `{email, name, password}` |
| POST | `/auth/tokens` | public | `{email, password}` → token |
| GET | `/me` | login | ผู้ใช้มี `must_change_password` (true = บัญชีที่ผู้ดูแลสร้างให้ ยังใช้รหัสผ่านชั่วคราว) |
| PUT | `/me/password` | login | `{old_password, new_password}` |
| GET | `/companies/{companyID}/access` | สมาชิก | role + permission ของตัวเอง (frontend ใช้ซ่อน/แสดงเมนู) |
| GET | `/companies/{companyID}/roles` | `identity.role:read` | `?q=&is_system=&sort=code\|name\|is_system` |
| GET | `/companies/{companyID}/roles/{roleID}` | `identity.role:read` | บทบาทหนึ่งรายการ (หน้าแก้ไขบทบาท) |
| POST | `/companies/{companyID}/roles` | `identity.role:manage` | `{code, name, description, permissions[]}` |
| PUT | `/companies/{companyID}/roles/{roleID}` | `identity.role:manage` | `{name, description, permissions[]}` |
| DELETE | `/companies/{companyID}/roles/{roleID}` | `identity.role:manage` | |
| GET | `/companies/{companyID}/members` | `identity.member:read` | `?q=&status=active,suspended&role_id=&sort=name\|email\|status\|joined_at` |
| POST | `/companies/{companyID}/members` | `identity.member:manage` | `{email, role_ids[], new_user?: {name, password}}` — ไม่มี `new_user` + ไม่พบบัญชี = 404 `user_not_found`; มี `new_user` = สร้างบัญชี (รหัสผ่านชั่วคราว, `must_change_password`) และสมาชิกใน transaction เดียว, อีเมลมีบัญชีแล้ว = 409 |
| GET | `/companies/{companyID}/members/{userID}` | `identity.member:read` | สมาชิกหนึ่งคน (หน้าจัดการสมาชิก) |
| PATCH | `/companies/{companyID}/members/{userID}` | `identity.member:manage` | `{status: "active"\|"suspended"}` |
| PUT | `/companies/{companyID}/members/{userID}/roles` | `identity.member:manage` | `{role_ids[]}` แทนที่ทั้งชุด |
| PUT | `/companies/{companyID}/members/{userID}/password` | `identity.member:manage` | `{password}` รหัสผ่านชั่วคราว → 204, ผู้ใช้ `must_change_password = true`; ตัวเอง = 422 `cannot_modify_your_own_membership`; สิทธิ์ไม่ครอบคลุมเป้าหมาย (เช่น owner) = 403; เป็นสมาชิกบริษัทอื่นด้วย (ทุกสถานะ) = 422 `user_is_a_member_of_other_companies` |

### รหัสผ่านชั่วคราว

บัญชีที่ผู้ดูแลสร้างให้ (`new_user`) หรือถูกรีเซ็ตรหัสผ่าน (`PUT .../password`, คำสั่ง `reset-password`) มี `must_change_password = true` จนกว่าจะเรียก `PUT /me/password`
- สถานะอยู่ที่บัญชี ไม่ใช่ token — session เดิมของผู้ใช้ก็ถูกบังคับให้เปลี่ยนรหัสผ่านด้วย
- ระหว่างนั้นทุก API ใต้บริษัทตอบ 403 `password_change_required` (ตรวจใน access resolution เดียวกับสิทธิ์ — ไม่มีคิวรีเพิ่ม)
- `/me`, `/me/password`, `/me/companies` ยังใช้ได้

### รายการสิทธิ์ (`platform/permissions`)

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/permissions` | login | สิทธิ์ทั้งระบบ `[{code, module, resource, action}]` ตามลำดับที่ module ลงทะเบียน — หน้ากำหนดบทบาทสร้างตารางสิทธิ์จากรายการนี้ |

แต่ละ module ประกาศ `AllPermissions` ใน `domain/value_objects` และ `Module.Permissions()`; `main.go` ลงทะเบียนทุก module (รหัสผิดรูปแบบ / ซ้ำ = panic ตอนเริ่มโปรแกรม)

## 4.5 Endpoint — organization

### บริษัท

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| POST | `/companies` | login | ผู้สร้างเป็น owner + ตั้งผังบัญชีมาตรฐานและค่าตั้งขาย / จัดซื้อ / คลัง / การเงินตาม `business_type` ใน transaction เดียว — 201 (ขั้นใดล้มเหลว = ไม่มีบริษัท) |
| GET | `/me/companies` | login | บริษัทที่ตัวเองเป็นสมาชิก `?q=&status=&sort=name\|code&page=&page_size=` |
| GET | `/me/companies/{companyID}` | สมาชิก | ข้อมูลสรุป `{id, code, name, tax_id, business_type, status}` (รายการ `/me/companies` มี `business_type` เช่นกัน) — ไม่ต้องมีสิทธิ์อ่านบริษัท (frontend ใช้แสดงชื่อบริษัท); ไม่ใช่สมาชิก = 404 |
| GET | `/me/companies/{companyID}/letterhead` | สมาชิก | หัวกระดาษเอกสารพิมพ์ `{name, legal_name_th, legal_name_en, tax_id, address{line, sub_district, district, province, postal_code, country}, phone, email, website}` — ไม่ใช่สมาชิก = 404 |
| GET | `/companies/{companyID}` | `organization.company:read` | |
| PUT | `/companies/{companyID}` | `organization.company:manage` | แทนที่ทั้งก้อน (ยกเว้น `code` / `business_type` — ส่งมาจะถูกละเว้น), ใช้ `status` เปิด/ปิดบริษัท; `amount_decimals` / `quantity_decimals` (0–6) เพิ่มได้ ลดไม่ได้ |

### ข้อมูลภายใต้บริษัท

prefix: `/api/v1/companies/{companyID}` — อ่านต้องมีสิทธิ์ `:read`, เขียนต้องมี `:manage` ของ resource นั้น และบริษัทต้อง `active`

| Resource | Endpoints | URL query (นอกจาก `q, sort, page, page_size`) | sort key |
|---|---|---|---|
| Branch | `GET`, `POST /branches`; `GET`, `PUT`, `DELETE /branches/{branchID}` | `status` | `code, name, tax_branch_no` |
| Business unit | `/business-units[/{businessUnitID}]` (เหมือนด้านบน) | `status, parent_id` | `code, name` |
| Department | `/departments[/{departmentID}]` | `status, parent_id, business_unit_id, branch_id` | `code, name` |
| Cost center | `/cost-centers[/{costCenterID}]` | `status, department_id, active_on` | `code, name, valid_from` |
| Project site | `/project-sites[/{projectSiteID}]` | `status` (planned/active/closed), `branch_id, cost_center_id, start_date, end_date` (ช่วงที่ซ้อนทับ) | `code, name, start_date` |
| Fiscal year | `GET`, `POST /fiscal-years`; `GET /fiscal-years/{fiscalYearID}` | `year` | `year` (ค่าเริ่มต้น `-year`) |
| Fiscal period | `GET /fiscal-periods`; `GET`, `PATCH /fiscal-periods/{fiscalPeriodID}` | `fiscal_year, status` (open/closed), `date` | `start_date` |
| เลขที่เอกสาร | `GET /document-numberings`; `PUT /document-numberings/{docType}` | — (ทุกชนิดเอกสาร พร้อม `example`) | `organization.numbering:read\|manage` |

### แม่แบบเอกสารพิมพ์ (ORG-11)

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/companies/{companyID}/document-templates` | สมาชิก | `?doc_type=&q=&status=&page=&page_size=` — ไม่มี `html` ในรายการ; เรียง `doc_type, is_default DESC, name` |
| GET | `/companies/{companyID}/document-templates/default?doc_type=` | สมาชิก | แม่แบบค่าเริ่มต้นพร้อม `html` — ไม่มี = 404 `document_template_not_found` (frontend ใช้แม่แบบมาตรฐาน) |
| GET | `/companies/{companyID}/document-templates/{templateID}` | สมาชิก | พร้อม `html` |
| POST | `/companies/{companyID}/document-templates` | `organization.document_template:manage` | `{doc_type, name, html, paper, status, is_default}` — 201; `is_default` ตั้งค่าเริ่มต้นใน transaction เดียวกัน |
| PUT | `/companies/{companyID}/document-templates/{templateID}` | manage | `{name, html, paper, status}` (`doc_type` / `is_default` ไม่เปลี่ยน; ปิดใช้งาน = ไม่เป็นค่าเริ่มต้นแล้ว) |
| PUT | `/companies/{companyID}/document-templates/{templateID}/default` | manage | ล้างค่าเริ่มต้นเดิมของชนิดนั้นแล้วตั้งใบนี้ (transaction เดียว); แม่แบบปิดใช้งาน = 422 `inactive_template_cannot_be_the_default` |
| DELETE | `/companies/{companyID}/document-templates/{templateID}` | manage | soft delete — 204 |
| GET | `/companies/{companyID}/document-assets` | สมาชิก | `{id, name, content_type, size, created_at}` |
| POST | `/companies/{companyID}/document-assets` | manage | `{name, data}` — `data` เป็น base64 หรือ data URL; ชนิดตรวจจาก magic bytes (PNG / JPEG) หรือเนื้อหา SVG ที่ผ่านกฎเดียวกับแม่แบบ; ≤ 500 KB; ชื่อซ้ำ 409 `asset_name_already_exists` |
| DELETE | `/companies/{companyID}/document-assets/{assetID}` | manage | ลบจริง — 204 |
| GET | `/companies/{companyID}/document-assets/{assetID}/content` | สมาชิก | ไฟล์รูป: `Content-Type` ตามชนิด, `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox`, `X-Content-Type-Options: nosniff`, `Cache-Control: private, max-age=86400`, `ETag` (รองรับ `If-None-Match` → 304) |

- **สิทธิ์อ่าน**: อ่านแม่แบบ / รูปใช้แค่การเป็นสมาชิกบริษัท (แบบเดียวกับ letterhead) — ผู้ที่เปิดเอกสารได้ต้องพิมพ์ได้ด้วยแม่แบบของบริษัท สิทธิ์อ่านเอกสารตรวจที่ module เจ้าของเอกสารแล้ว และแม่แบบไม่มีข้อมูลธุรกิจ; `organization.document_template:read` ใช้คุมเมนู / หน้าจัดการแม่แบบ, `manage` คุมการเขียนทั้งหมด
- **ตรวจตอนบันทึก** (แม่แบบ และ SVG): `<script`, attribute `on*=`, `javascript:` / `vbscript:`, แท็ก iframe / object / embed / frame / frameset / base / meta / link / form / applet, `@import`, `expression(`, `url(//…)` และ URL ภายนอก (`http:` / `https:` / `//`) ใน `src` / `href` / `srcset` / `action` / `poster` / `background` / `xlink:href` → 400 `template_contains_disallowed_content` ข้อความ `template contains disallowed content: <สิ่งที่พบ>`; HTML ว่างหรือเกิน 200 KB → 400
- `doc_type`: `sales.quotation`, `sales.invoice`, `sales.service_invoice`, `sales.tax_invoice`, `sales.deposit`, `sales.billing_note`, `sales.credit_note`, `purchasing.order`, `purchasing.work_order`, `purchasing.deposit`, `finance.receipt`, `finance.wht_certificate`, `finance.pnd3`, `finance.pnd53`, `finance.pp30`, `finance.vat_report_output`, `finance.vat_report_input`, `manufacturing.production_order`, `petty_cash.voucher`, `petty_cash.replenishment`, `hr.pay_run`, `hr.contractor_slip`, `hr.payslip`; `paper`: `a4_portrait` (ค่าเริ่มต้น) / `a4_landscape` / `a5_portrait`

### Request body (organization)

```jsonc
// POST /companies   (ต้องมี code, name, business_type — ที่เหลือมีค่าเริ่มต้น)
// business_type: service (บริการทั่วไป) | trading (ซื้อขายสินค้า) | manufacturing (ผลิตสินค้า) | construction (ก่อสร้าง) — แก้ไม่ได้ภายหลัง
{ "code": "ACME", "name": "ACME", "business_type": "trading", "tax_id": "0105556000000" }

// PUT /companies/{companyID}   (แทนที่ทั้งก้อน — ต้องส่ง name, base_currency, fiscal_year_start_month, status; code แก้ไม่ได้)
{ "name": "ACME", "tax_id": "0105556000000",
  "legal_name_th": "บริษัท แอคมี จำกัด", "legal_name_en": "ACME Co., Ltd.",
  "address": { "line": "", "sub_district": "", "district": "", "province": "", "postal_code": "10110", "country": "TH" },
  "phone": "", "email": "", "website": "", "base_currency": "THB", "fiscal_year_start_month": 1,
  "amount_decimals": 2, "quantity_decimals": 2, "status": "active" }

// POST/PUT /branches   (status: ค่าเริ่มต้น active ตอน POST, บังคับส่งตอน PUT)
{ "code": "HQ", "name": "สำนักงานใหญ่", "tax_branch_no": "00000", "address": { … }, "phone": "", "status": "active" }

// POST/PUT /business-units
{ "code": "RETAIL", "name": "ค้าปลีก", "parent_id": null, "status": "active" }

// POST/PUT /departments
{ "code": "ACC", "name": "บัญชี", "parent_id": null, "business_unit_id": null, "branch_id": null, "status": "active" }

// POST/PUT /cost-centers
{ "code": "CC100", "name": "…", "department_id": null, "valid_from": "2026-01-01", "valid_to": null, "status": "active" }

// POST/PUT /project-sites   (status: planned | active | closed — closed ต้องมี end_date)
{ "code": "P001", "name": "…", "branch_id": null, "cost_center_id": null, "address": { … },
  "start_date": "2026-01-01", "end_date": null, "status": "planned" }

// POST /fiscal-years   (start_date ต้องเป็นวันที่ 1 ของเดือน → สร้าง 12 งวด)
{ "year": 2026, "start_date": "2026-01-01" }

// PATCH /fiscal-periods/{id}   (ต้องมีสิทธิ์ organization.fiscal_period:close)
{ "status": "closed" }
```

## 4.6 Endpoint — ledger

prefix: `/api/v1/companies/{companyID}` — การเขียนทุกตัวต้องให้บริษัท `active`

**จำนวนเงิน / จำนวนสินค้า** (ใช้กับ ledger และ inventory):
- request รับเป็น string `"1234.5"` (แนะนำ) หรือ number — ทศนิยมไม่เกินที่บริษัทกำหนด (`amount_decimals` / `quantity_decimals`) ไม่งั้น 400
- response ส่งเป็น string ตามค่าจริง เช่น `"1200"`, `"30000.5"` — frontend จัดรูปแบบการแสดงผลตามทศนิยมของบริษัท

### ผังบัญชี / สมุดรายวัน

| Resource | Endpoints | URL query (นอกจาก `q, sort, page, page_size`) | sort key | Permission |
|---|---|---|---|---|
| Account | `GET`, `POST /accounts`; `GET`, `PUT`, `DELETE /accounts/{accountID}` | `type` (asset,liability,equity,revenue,expense,suspense), `status`, `postable=true\|false`, `parent_id` | `code, name, type` | `ledger.account:read\|manage` |
| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/accounts/tree` | `ledger.account:read` | ทุกบัญชีของบริษัท (ทุกสถานะ) เรียงตามรหัส ไม่แบ่งหน้า — 1 คิวรี; หน้าผังบัญชีสร้างต้นไม้จาก `parent` (ผังบัญชีมีหลักร้อยบัญชี จึงส่งทั้งชุด) |
| POST | `/accounts/defaults` | `ledger.account:manage` | สร้างผังบัญชีมาตรฐานตามประเภทธุรกิจของบริษัท (บริการ 245 / ซื้อขาย 259 / ผลิต 274 / ก่อสร้าง 261 บัญชี — ดู 01-requirements LED-10; บริษัทใหม่ได้ผังนี้ตอนสร้างบริษัทแล้ว) + สมุด GEN / CRJ / CDJ (ข้ามรหัสสมุดที่มีอยู่) ใน transaction เดียว → 201 `{accounts, journals}`; บริษัทมีบัญชีอยู่แล้ว = 409 `chart_of_accounts_already_has_accounts` |

| Resource | Endpoints | URL query (นอกจาก `q, sort, page, page_size`) | sort key | Permission |
|---|---|---|---|---|
| Journal | `GET`, `POST /journals`; `GET`, `PUT`, `DELETE /journals/{journalID}` | `status` | `code, name` | `ledger.journal:read\|manage` |

### รายการบัญชี

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/journal-entries` | `ledger.entry:read` | `?q=&status=draft,posted,reversed&journal_id=&account_id=&start_date=&end_date=&sort=entry_date\|entry_no\|created_at` (ค่าเริ่มต้น `-entry_date,-entry_no`) |
| POST | `/journal-entries` | `ledger.entry:manage` (+ `ledger.entry:post` ถ้า `status: "posted"`) | สร้าง draft หรือสร้างแล้วผ่านทันที — 201 |
| GET | `/journal-entries/{entryID}` | `ledger.entry:read` | พร้อมบรรทัด (ชื่อบัญชีจาก JOIN; มิติวิเคราะห์เป็น id) |
| PUT | `/journal-entries/{entryID}` | `ledger.entry:manage` | แทนที่ draft ทั้งก้อน |
| PATCH | `/journal-entries/{entryID}` | `ledger.entry:post` | `{"status": "posted"}` — เปลี่ยนได้ทางเดียว |
| DELETE | `/journal-entries/{entryID}` | `ledger.entry:manage` | เฉพาะ draft — 204 |
| POST | `/journal-entries/{entryID}/reversals` | `ledger.entry:post` | `{"date": "2026-12-31", "description": ""}` → คืนรายการกลับที่ผ่านแล้ว — 201; รายการปิดบัญชี = 422 `fiscal_year_is_closed_(reopen_the_year-end_closing_first)` (ใช้ reopen แทน); ต้นฉบับมีรายการกลับอัตโนมัติ = กลับ / ลบรายการนั้นด้วยใน transaction เดียว |

รายการบัญชี (ทั้ง list และรายละเอียด) มีฟิลด์เพิ่ม:
- `adjusting_period` (งวดปรับปรุง = งวดที่ 13), `is_closing` (รายการปิดบัญชีสิ้นปี)
- `template` (`accrued_revenue`, `accrued_expense`, `deferred_revenue`, `prepaid_expense`, `other` หรือ `""`), `auto_reverse`, `is_auto_reversal`
- `auto_reversal`: `{id, entry_no, date, status}` ของรายการกลับอัตโนมัติ (`entry_no: null` + `status: "draft"` = ค้างรองวด) — JOIN ในคิวรีเดียวกับรายการ

POST / PUT `/journal-entries` รับ `"adjusting_period": true` — วันที่ต้องเป็นวันสิ้นปีบัญชี (ไม่ใช่ = 422 `adjusting-period_entries_must_be_dated_the_last_day_of_the_fiscal_year`); ผ่านได้เมื่องวด 12 ปิดแล้วและปียังไม่ปิดบัญชี

### รายการปรับปรุง / ปิดบัญชีสิ้นปี

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/adjusting-entries` | `ledger.entry:read` | รายการที่มี `template` — query เดียวกับ `/journal-entries` + `template=accrued_revenue,…` |
| POST | `/adjusting-entries` | `ledger.entry:manage` + `ledger.entry:post` | สร้างแล้วผ่านทันที — 201; `template` บังคับ, `auto_reverse` ไม่ส่ง = true (ยกเว้น `other` = false); วันที่ = วันสิ้นปี (`adjusting_period: true`) หรือวันสิ้นเดือน (อื่น = 422 `adjusting_entries_must_be_dated_the_last_day_of_a_period`); `template` ไม่รู้จัก = 400 `invalid_adjusting_entry_template` |
| GET | `/adjusting-entries/templates` | `ledger.entry:read` | `[{template, balance_debit, balance_account, result_account, auto_reverse}]` — บัญชีตั้งต้นจากผังมาตรฐาน (ไม่มีในผัง = `null`) |
| GET | `/opening-balances` | `ledger.entry:read` | `{entry, suspense}` — `entry` = งบทดลองยกมาที่ผ่านแล้ว (รูปแบบเดียวกับ `/journal-entries/{id}`, `null` = ยังไม่ลง), `suspense` = บัญชีพักที่ยังมียอด `[{account, balance}]` (เดบิตเป็นบวก) |
| POST | `/opening-balances` | `ledger.entry:manage` + `ledger.entry:post` | `{journal_id, date, description?, reference?, lines[{account_id \| account_code, description?, debit, credit}]}` (≤ 500) → 201 รายการที่ผ่านแล้ว (`is_opening: true`); รหัสไม่พบ / บัญชีคุม / ปิดใช้ = 422 `…: line N account <code>`; ไม่สมดุล = 422; มีรายการยกมาที่ผ่านแล้ว = 409 `opening_balances_are_already_posted` (กลับรายการเดิมก่อน) |
| POST | `/adjusting-entries/pending-reversals` | `ledger.entry:post` | ผ่านรายการกลับอัตโนมัติที่ค้างและงวดเปิดแล้ว → `{"posted": n}` (ปกติผ่านเองตอนสร้างปีบัญชีใหม่) |
| GET | `/year-end-closings` | `ledger.report:read` | ทุกปีบัญชี (ล่าสุดก่อน): `fiscal_year, start_date, end_date, deadline` (สิ้นปี + 120 วัน), `status` (`open`/`closed`), `deadline_status` (`on_time`/`overdue`/`closed`), `periods, open_periods, can_close, can_reopen, closing` |
| GET | `/year-end-closings/{fiscalYear}` | `ledger.report:read` | เหมือนข้างบน + `suspense` (บัญชีพักที่มียอด ณ สิ้นปี), `settings_ready` |
| POST | `/year-end-closings/{fiscalYear}/close` | `ledger.year_end:close` | ไม่มี body → 200 พร้อม `closing: {net_income, entry_id, entry_no, closed_at, closed_by}` |
| POST | `/year-end-closings/{fiscalYear}/reopen` | `ledger.year_end:close` | กลับรายการปิดบัญชี (`closing.reversal_no`) → `status: "open"` |
| GET / PUT | `/ledger-settings` | `ledger.account:read` / `ledger.account:manage` | `{retained_earnings_account_id, income_summary_account_id, closing_journal_id}` (GET คืนเป็น `{id, code, name}`) — ค่าเริ่มต้นจากผังมาตรฐาน 3302000000 / 3303000000 / GEN |

ข้อผิดพลาดของการปิดบัญชี:

| Status | code | เมื่อ |
|---|---|---|
| 404 | `fiscal_year_not_found` | ไม่มีปีบัญชีนั้น |
| 422 | `all_periods_of_the_fiscal_year_must_be_closed` | งวด 1–12 ยังเปิด (`details`) |
| 422 | `suspense_accounts_must_have_a_zero_balance_at_year_end` | บัญชีพักมียอด (`details`) |
| 409 | `fiscal_year_is_already_closed` | ปิดซ้ำ |
| 422 | `fiscal_year_is_not_closed` | reopen ปีที่ยังไม่ปิด |
| 422 | `the_next_fiscal_year_is_closed_(reopen_it_first)` | reopen เมื่อปีถัดไปปิดแล้ว |
| 422 | `fiscal_year_is_closed_(reopen_the_year-end_closing_first)` | ผ่าน / กลับรายการวันที่ในปีที่ปิดแล้ว |
| 422 | `ledger_settings_are_incomplete_(retained_earnings_account_/_closing_journal)` | ยังไม่ตั้งค่า |

รายการปิดบัญชี: บรรทัดล้างยอดรายได้ / ค่าใช้จ่ายรายบัญชีเข้าบัญชีสรุปผลกำไรขาดทุน แล้วโอนยอดสุทธิเข้ากำไรสะสม (ไม่ตั้งบัญชีสรุป = เข้ากำไรสะสมตรง) — อ้างอิง `FY{ปี}`, ลงวันสิ้นปีในงวดปรับปรุง

### รายงาน (`ledger.report:read`) — endpoint เดียว เลือกด้วย `book`

หน้ารายงานของ frontend เป็นหน้าเดียว:
- ฟอร์มเลือกรายงานจะตั้ง `book` และใช้ parameter ชื่อเดียวกันทุกรายงาน
- parameter ที่รายงานนั้นไม่ใช้ถูกเพิกเฉย จึงเปลี่ยน `book` โดยคงค่าอื่นใน URL ไว้ได้

```text
หน้า frontend:  /ledger/reports?book=balance-sheet&start_date=2026-01-01&end_date=2026-12-31
เรียก API:      GET /api/v1/companies/{id}/reports?book=balance-sheet&start_date=2026-01-01&end_date=2026-12-31
```

| `book` | parameter ที่ใช้ | ผลลัพธ์ |
|---|---|---|
| `trial-balance` | `start_date`, `end_date` (บังคับ, ปีบัญชีเดียวกัน) | งบทดลอง — ยอดเดบิตเป็นบวก; `prior_years_earnings` + ผลรวม `closing_balance` = 0 |
| `balance-sheet` | `end_date` (บังคับ = ณ วันที่; `start_date` ไม่ใช้) | งบแสดงฐานะการเงิน — ยอดตามด้านปกติของหมวด, บรรทัดมี `level`, `is_header`; `suspense` / `total_suspense` = บัญชีพักที่ยังมียอด (เดบิตเป็นบวก): `total_assets + total_suspense = total_liabilities_and_equity` |
| `income-statement` | `start_date`, `end_date` (บังคับ) | งบกำไรขาดทุน — `suspense` / `total_suspense` = ยอดเคลื่อนไหวของบัญชีพักในช่วง (เดบิตเป็นบวก) แสดงแยก **ไม่รวมใน `net_income`** |
| `general-ledger` | `account_id`, `start_date`, `end_date` (บังคับ), `page`, `page_size` | บัญชีแยกประเภทของบัญชีเดียว — มี `meta` สำหรับแบ่งหน้าบรรทัด; `balance` คือยอดสะสมรวมยอดยกมา |
| `dbd-balance-sheet` | `end_date` (บังคับ) | งบแสดงฐานะการเงินตามแบบกรมพัฒนาธุรกิจการค้า — `columns` (ปีนี้ + ปีก่อน ณ วันเดียวกัน ถ้ามีปีบัญชี) และ `rows: [{key, kind: header\|line\|subtotal\|total, level, amounts[]}]` (`key` แปลชื่อที่ frontend); `total_assets` = `total_liabilities_equity`; ปีก่อนยังไม่ปิด = บรรทัด `retained_unclosed` |
| `dbd-income-statement` | `end_date` (บังคับ) | งบกำไรขาดทุนตามแบบ — ตั้งแต่ต้นปีบัญชีถึง `end_date` (+ ช่วงเดียวกันของปีก่อน); รวมรายการปรับปรุง ไม่รวมรายการปิดบัญชี; บัญชีพักไม่อยู่ในงบ |

- response ทุกรายงานมี `data.book` บอกชนิดรายงาน — frontend ใช้เลือกรูปแบบการแสดงผล
- `book` ไม่มี / ไม่รู้จัก, หรือขาด parameter ที่บังคับ → `400 invalid_query_parameter` (ข้อความบอกค่าที่ใช้ได้)

### บัญชีพัก (`type: suspense`)

หมวดที่ 6 ของผังมาตรฐาน — พักรายการที่ยังระบุไม่ได้ เช่น เงินเข้าบัญชีธนาคารแต่ยังไม่รู้ว่าเป็นของใคร (พักรับ) แล้วโอนไปบัญชีที่ถูกต้องเมื่อตรวจสอบได้ ให้ยอดตามสมุดเงินฝากตรงกับสมุดบัญชี
- ยอดสะสมต่อเนื่องแบบบัญชีงบฐานะการเงิน (ไม่เริ่มใหม่ทุกปีบัญชี) และ**ไม่เข้างบกำไรขาดทุน**
- งบแสดงฐานะการเงินแสดงแยกเป็นส่วน "บัญชีพักรอตรวจสอบ" — ควรเป็นศูนย์; หน้ารายงานเตือนเมื่อยังมียอด
- งบกำไรขาดทุนแสดงยอดเคลื่อนไหวของบัญชีพักในช่วงเป็นส่วนแยกท้ายงบ (ไม่รวมในกำไรสุทธิ) — งบระหว่างปีเห็นรายการพักชัดเจน, ก่อนปิดงบโอนไปบัญชีที่ถูกต้องจนเป็นศูนย์ (ตัดสินใจ 2026-11-23: บัญชี 6100–6300 คงเป็นบัญชีพัก)

### Request body (ledger)

```jsonc
// POST/PUT /accounts   (postable: ค่าเริ่มต้น true ตอน POST, บังคับส่งตอน PUT)
{ "code": "1101", "name": "เงินสด", "name_en": "Cash", "type": "asset", "parent_id": "<id บัญชีคุม>", "postable": true, "status": "active", "description": "เงินสดในมือ" }

// POST/PUT /journals — number_template ไม่ส่ง = "{prefix}{fy}-{seq:6}" (prefix = code)
{ "code": "JV", "name": "สมุดรายวันทั่วไป", "number_template": "{prefix}{bb}{mm}-{seq:4}", "status": "active" }

// POST/PUT /journal-entries   (status เฉพาะ POST: "draft" ค่าเริ่มต้น | "posted")
{ "journal_id": "…", "date": "2026-01-10", "description": "ค่าเช่า", "reference": "INV-001", "status": "draft",
  "lines": [
    { "account_id": "…", "debit": "1200", "description": "ค่าเช่าเดือนมกราคม",
      "branch_id": null, "department_id": null, "cost_center_id": null, "project_site_id": null },
    { "account_id": "…", "credit": "1200" } ] }
```

## 4.7 Endpoint — inventory

prefix: `/api/v1/companies/{companyID}` — การเขียนทุกตัวต้องให้บริษัท `active`

| Resource | Endpoints | URL query (นอกจาก `q, sort, page, page_size`) | Permission |
|---|---|---|---|
| หน่วยนับ | `GET`, `POST /uoms`; `GET`, `PUT`, `DELETE /uoms/{uomID}` | `status` | `inventory.uom:read\|manage` |
| หมวดสินค้า | `/item-categories[/{categoryID}]` | `status` | `inventory.category:read\|manage` |
| คลัง | `/warehouses[/{warehouseID}]` | `status, branch_id` | `inventory.warehouse:read\|manage` |
| สินค้า | `/items[/{itemID}]` | `type` (stock,non_stock,service), `status, category_id, uom_id` | `inventory.item:read\|manage` |

### เอกสารสต็อก

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/stock-documents` | `inventory.document:read` | `?q=&type=receipt,issue,transfer,adjustment,opening&status=&warehouse_id=&item_id=&start_date=&end_date=&sort=date\|document_no\|created_at` |
| POST | `/stock-documents` | `inventory.document:manage` (+ `post` ถ้า `status: "posted"`) | 201 |
| GET | `/stock-documents/{documentID}` | `inventory.document:read` | พร้อมบรรทัด (มูลค่า FIFO หลังผ่าน) |
| PUT | `/stock-documents/{documentID}` | `inventory.document:manage` | แทนที่ draft ทั้งก้อน |
| PATCH | `/stock-documents/{documentID}` | `inventory.document:post` | `{"status": "posted"}` ผ่าน / `{"status": "cancelled"}` ยกเลิก |
| DELETE | `/stock-documents/{documentID}` | `inventory.document:manage` | เฉพาะ draft — 204 |
| POST | `/stock-documents/opening-imports` | `inventory.document:manage` + `inventory.document:post` | สินค้ายกมา `{date, description?, items[{item_code, warehouse_code, quantity, unit_cost}]}` (1–500, รหัสไม่สนตัวพิมพ์) → 201 `[DocumentSummary]` เอกสาร `opening` ที่ผ่านแล้วคลังละใบ; ผิดรายแถว = `item N: …` (400 / 404 `item not found` / `warehouse not found` / 422 ไม่ใช่สินค้าสต็อก / คลังปิดใช้) — ทั้งชุด rollback |

```jsonc
// POST /stock-documents
{ "type": "receipt", "date": "2026-01-05", "warehouse_id": "…", "reference": "PO-001", "status": "draft",
  "lines": [ { "item_id": "…", "quantity": "10", "unit_cost": "12.50" } ] }
// receipt: unit_cost บังคับ | issue / transfer: ห้ามส่ง unit_cost (FIFO)
// transfer: ต้องมี "to_warehouse_id" | adjustment: quantity บวก = เพิ่ม (ต้องมี unit_cost), ลบ = ลด (FIFO)
```

### รายงาน (`inventory.report:read`) — ผ่าน `GET /reports?book=` เดียวกับ ledger

| `book` | parameter | ผลลัพธ์ |
|---|---|---|
| `stock-on-hand` | `end_date` (บังคับ = ณ วันที่), `warehouse_id, item_id, category_id, q, sort` (item_code, item_name, warehouse_code, quantity, value), `page, page_size` | แถวต่อสินค้า × คลัง: จำนวน + มูลค่า; `total_value` = มูลค่ารวมทุกแถวที่ตรงเงื่อนไข; `meta` แบ่งหน้า |
| `stock-card` | `item_id, start_date, end_date` (บังคับ), `warehouse_id` (ไม่ส่ง = ทุกคลัง), `page, page_size` | ยอดยกมา + การเคลื่อนไหว (± จำนวน / มูลค่า) พร้อมยอดสะสม; `meta` แบ่งหน้า |

| `reorder` | `end_date` (บังคับ = ณ วันที่), `category_id, q, all` (`true` = ทุกสินค้าที่ตั้งจุดสั่งซื้อ), `sort` (item_code, item_name, gap), `page, page_size` | แถวต่อสินค้า: `reorder_point, on_hand` (ทุกคลัง), `on_order` (ค้างรับตามใบสั่งซื้อที่อนุมัติ), `shortage` |

### ใบตรวจนับสต็อก

| Method | Path | Permission | หมายเหตุ |
|---|---|---|---|
| GET | `/stock-counts` | `inventory.count:read` | `?q=&status=draft,confirmed,cancelled&warehouse_id=&start_date=&end_date=&sort=date\|count_no\|created_at` — แถวมี `line_count, counted_count, difference_count, adjustment` |
| POST | `/stock-counts` | `inventory.count:manage` | `{"warehouse_id", "date", "description", "category_id", "all_items"}` → 201 พร้อมรายการสินค้า + ยอดตามระบบ; เกิน 500 รายการ = 422 |
| GET | `/stock-counts/{countID}` | `inventory.count:read` | พร้อมบรรทัด (`system_quantity, counted_quantity, difference, unit_cost, note`) |
| PUT | `/stock-counts/{countID}` | `inventory.count:manage` | `{"description", "lines": [{"item_id", "counted_quantity", "unit_cost", "note"}]}` แทนที่ทั้งก้อน (เฉพาะ draft) |
| PATCH | `/stock-counts/{countID}` | `inventory.count:manage` + `inventory.document:post` | `{"status": "confirmed"}` ออกเลขที่ + ใบปรับปรุง (ผ่านแล้ว) / `{"status": "cancelled"}` ยกเลิกใบปรับปรุงด้วย |
| DELETE | `/stock-counts/{countID}` | `inventory.count:manage` | เฉพาะ draft — 204 |

- 404 `stock_count_not_found`; 422 `only_draft_stock_counts_can_be_changed`, `only_confirmed_stock_counts_can_be_cancelled`, `no_counted_quantity_has_been_entered`, `unit_cost_is_required_for_a_counted_surplus_of_an_item_without_previous_cost` (`details` = รหัสสินค้า)

### ค่าตั้งบัญชีสินค้า / ปรับปรุงสิ้นงวด

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET / PUT | `/inventory-settings` | `inventory.settings:read\|manage` | `default_purchase_account_id, default_inventory_account_id, cogs_account_id, journal_id` + `accounting_systems` (อ่านอย่างเดียว) |
| PUT | `/inventory-settings/accounting-systems/{fiscalYear}` | `inventory.settings:manage` | `{"system": "periodic"}` — ใช้ตั้งแต่ปีนั้น; ปีที่มีเอกสารผ่านแล้ว = 422 |
| GET | `/inventory-closings` | `inventory.closing:read` | `?fiscal_year=&status=posted,cancelled&sort=period_end\|created_at` |
| POST | `/inventory-closings` | `inventory.closing:post` | `{"date": "2026-01-31"}` (วันใดก็ได้ในงวด) → 201 พร้อม `adjustment`, `entry_no` |
| PATCH | `/inventory-closings/{closingID}` | `inventory.closing:post` | `{"status": "cancelled"}` กลับรายการบัญชี |

หมวดสินค้า / สินค้า รับ `purchase_account_id`, `inventory_account_id` เพิ่ม (ไม่ส่ง = ใช้ของหมวด / ค่าเริ่มต้น)

## 4.8 Endpoint — purchasing

| Resource | Path | Filter เพิ่ม | สิทธิ์ |
|---|---|---|---|
| ค่าตั้ง | `GET`, `PUT /purchasing-settings` | — | `purchasing.settings:read\|manage` |
| ผู้ขาย | `/suppliers[/{supplierID}]` | `status, vat_registered` | `purchasing.supplier:read\|manage` |
| ใบสั่งซื้อ | `GET`, `POST /purchase-orders`; `GET`, `PUT`, `PATCH`, `DELETE /purchase-orders/{orderID}` | `status, supplier_id, item_id, start_date, end_date`; sort `date\|order_no\|created_at` | `purchasing.order:read\|manage`; `PATCH {"status":"approved"}` ต้องมี `purchasing.order:approve` |
| ใบรับสินค้า | `GET`, `POST /goods-receipts`; `GET`, `PATCH /goods-receipts/{receiptID}` | `status, supplier_id, order_id, start_date, end_date` | `purchasing.receipt:read\|post` |
| ใบแจ้งหนี้ | `GET`, `POST /supplier-invoices`; `GET`, `PATCH /supplier-invoices/{invoiceID}` | เหมือนใบรับสินค้า | `purchasing.invoice:read\|post` |
| ใบลดหนี้ผู้ขาย | `GET`, `POST /supplier-credit-notes`; `GET`, `PATCH /supplier-credit-notes/{creditNoteID}` | `status, supplier_id, invoice_id, start_date, end_date`; sort `date\|document_no` | `purchasing.invoice:read\|post` |
| เจ้าหนี้ยกมา | `GET`, `POST /purchase-openings`; `POST /purchase-openings/import`; `GET`, `PATCH /purchase-openings/{invoiceID}`; `POST /purchase-openings/{id}/tax-invoices`, `PATCH .../tax-invoices/{tiID}` | `status, supplier_id, start_date, end_date, q` | `purchasing.invoice:read\|post` |

ยอดยกมา (ลูกหนี้ / เจ้าหนี้):

```text
POST /sales-openings    {customer_id, reference?, date, due_date, description?, amount, undue_vat?, offset_account_id}
POST /purchase-openings {supplier_id, supplier_invoice_no, invoice_date?, date, due_date, description?, amount, undue_vat?, offset_account_id}
  amount = ยอดค้างรวม VAT (> 0); undue_vat = ภาษียังไม่ถึงกำหนดในยอด (0 ≤ x < amount) — 400 เมื่อผิด
POST /sales-openings/import    {offset_account_id, items: [{customer_code | customer_id, ...}]}
POST /purchase-openings/import {offset_account_id, items: [{supplier_code | supplier_id, ...}]}
  ≤ 500 ใบ, ทรานแซกชันเดียว — error.message ขึ้นต้น "item N:" (N นับจาก 1) → 201 {data: [{id, code}]}
ใบลดหนี้อ้างใบยกมา = 422; ยกเลิกใบที่รับ / จ่ายแล้ว = 422
```

- ใบสั่งซื้อ `PATCH` รับ `approved` / `closed` / `cancelled`; ใบรับ / ใบแจ้งหนี้ `PATCH` รับเฉพาะ `cancelled`
- ใบรับ / ใบแจ้งหนี้ไม่มี draft — `POST` = ลงบัญชีทันที (response มี `entry_no` ของ ledger, ใบรับมี `stock_document_no` ของ inventory)

```jsonc
// POST /purchase-orders
{ "supplier_id": "…", "date": "2026-02-01", "delivery_date": "2026-02-10", "price_includes_vat": false,
  "lines": [ { "item_id": "…", "quantity": "10", "unit_price": "100" } ] }
// POST /goods-receipts — warehouse_id บังคับเมื่อมีสินค้า stock
{ "order_id": "…", "date": "2026-02-10", "warehouse_id": "…", "lines": [ { "order_line_no": 1, "quantity": "4" } ] }
// POST /supplier-invoices — unit_price ไม่ส่ง = ราคาใบสั่งซื้อ; invoice_date ไม่ส่ง = date
{ "order_id": "…", "supplier_invoice_no": "INV-001", "date": "2026-02-15",
  "lines": [ { "order_line_no": 1, "quantity": "4", "unit_price": "110" } ] }
// POST /supplier-credit-notes — return: quantity (+ unit_price ≤ ราคาใบแจ้งหนี้), allowance: amount; credit_note_date ไม่ส่ง = date
{ "invoice_id": "…", "supplier_credit_note_no": "CN-77", "date": "2026-02-20", "kind": "return", "reason": "สินค้าชำรุด",
  "warehouse_id": "…", "lines": [ { "invoice_line_no": 1, "quantity": "1" } ] }
```

- **ใบลดหนี้ผู้ขาย** (`purchasing.credit_note`, PCN): ลงบัญชีทันที — Dr เจ้าหนี้ / Cr ภาษีซื้อ + (perpetual + ส่งคืนสินค้า stock: Cr สินค้าคงเหลือตามต้นทุน FIFO ที่ตัดออก, ส่วนต่างลงผลต่างราคา; อื่น ๆ: Cr `purchase_returns_account_id` หรือบัญชีซื้อของสินค้า)
  - ตัดยอดค้างของใบแจ้งหนี้เหมือนการจ่ายเงิน (ไม่เกินยอดค้าง, aging / ใบค้างจ่ายหักให้อัตโนมัติ); ใบแจ้งหนี้ที่มีใบลดหนี้ยกเลิกไม่ได้ (422 `invoice_has_credit_notes_(cancel_the_credit_notes_first)`)
  - คืนได้ไม่เกินจำนวนที่ยังไม่คืน / ลดได้ไม่เกินมูลค่าบรรทัดที่ยังไม่ลด (422 `credit_exceeds_what_is_left_on_the_invoice`); เลขที่ใบลดหนี้ผู้ขายซ้ำ = 409
  - ใบแจ้งหนี้มี `credited_amount` (รวม VAT) และต่อบรรทัด `line_no`, `returned_quantity`, `credited_amount`; `outstanding` = ยอดรวม − จ่าย − ลดหนี้

### รายงาน (`purchasing.report:read`)

| `book` | parameter | ผลลัพธ์ |
|---|---|---|
| `outstanding-purchase-orders` | `supplier_id, item_id, q, sort` (date, order_no, supplier_code, delivery_date), `page, page_size` | บรรทัดใบสั่งซื้อที่ค้างรับ (`to_receive`) หรือค้างแจ้งหนี้ (`to_invoice`) |
| `ap-aging` | `end_date` (บังคับ), `supplier_id, q, page, page_size` | ยอดค้างต่อผู้ขาย (หักยอดจ่าย / ลดหนี้ถึงวันที่รายงาน): `not_due, days_1_30, days_31_60, days_61_90, over_90, total` + `totals` รวมทุกผู้ขาย |
| `input-vat` | `start_date, end_date` (บังคับ, ตามวันที่บันทึกบัญชี), `supplier_id, sort` (date, document_no, supplier_name), `page, page_size` | ภาษีซื้อ: ใบแจ้งหนี้ที่มี VAT + ใบลดหนี้ผู้ขาย (ติดลบ) — `kind, tax_invoice_no, tax_invoice_date, reference_no, supplier, tax_id, branch_no, base, tax`; `total_base`, `total_tax` |

- ใบแจ้งหนี้มี `paid_amount`, `outstanding` เพิ่ม — ยอดจ่ายมาจากใบสำคัญจ่ายของการเงิน (ดู 4.10)

### ซื้อสินค้า / จ้างบริการ (แยกสาย — ตัดสินใจ 2026-11-28)

ทุกประเภทธุรกิจมีทั้ง 2 สาย; จุดเกิดภาษีซื้อกำหนดที่ชนิดเอกสาร (ม.82/3, ม.86 — ขอคืนภาษีซื้อได้เมื่อได้รับใบกำกับภาษี)

**รายการรวม "เอกสารซื้อ"**: `GET /purchase-documents?type=&status=&supplier_id=&q=&start_date=&end_date=&sort=&page=&page_size=`

- `type` (คั่นด้วย comma, ไม่ส่ง = ทุกชนิดที่มีสิทธิ์อ่าน): `order` (PO), `receipt` (RC), `invoice` (PI), `work_order` (WO), `service_acceptance` (SA), `service_invoice` (SI) — ผิด = 400 `type_must_be_…`
- สิทธิ์: คืนเฉพาะชนิดที่ผู้ใช้มีสิทธิ์อ่าน (สิทธิ์เดียวกับ endpoint รายการของชนิดนั้น); ขอเฉพาะชนิดที่ไม่มีสิทธิ์ = 403
- `status`: `draft, approved, closed` (ใบสั่ง), `posted` (ใบรับ / ใบแจ้งหนี้), `cancelled` (ทุกชนิด); `sort`: `date | document_no` (ค่าเริ่มต้น `-date, -document_no`); วันที่ = วันที่ใบสั่ง / วันที่รับ / วันที่บันทึกบัญชี
- query เดียว: `UNION ALL` ของ `purchasing_orders` / `purchasing_receipts` / `purchasing_invoices` (แต่ละส่วนกรองบริษัท / สาย (kind) / ผู้ขาย / สถานะ / ช่วงวันที่ด้วย index `(company_id, วันที่)` ของตาราง) แล้ว JOIN ผู้ขาย ค้นหา (เลขที่ / อ้างอิง / รหัส / ชื่อผู้ขาย) เรียงและแบ่งหน้าในฐานข้อมูล

```jsonc
// แถว — total: null สำหรับใบรับ / ตรวจรับงาน; outstanding / vat_status เฉพาะใบแจ้งหนี้ (null สำหรับชนิดอื่น)
{ "type": "service_invoice", "id": "…", "document_no": "SI2026-000002", "date": "2026-11-24",
  "supplier": { "id": "…", "code": "S001", "name": "…" }, "status": "posted", "reference": "SV-2611-002",
  "total": "8560", "outstanding": "8560", "vat_status": "undue" }
```

| สาย | เอกสาร (เลขที่ตั้งได้) | Path | ภาษีซื้อ |
|---|---|---|---|
| สินค้า | ใบสั่งซื้อ PO → ใบรับสินค้า RC → ซื้อสินค้า PI | `/purchase-orders`, `/goods-receipts`, `/supplier-invoices` | เกิดตามวันที่ใบกำกับ (ส่งมอบสินค้า) |
| บริการ | ใบสั่งจ้าง WO → ตรวจรับงาน SA → ซื้อบริการ SI | `/work-orders`, `/service-acceptances`, `/supplier-service-invoices` | ลง **ภาษีซื้อยังไม่ถึงกำหนด** จนบันทึกใบกำกับภาษีที่ได้รับ |

- รายการชนิดผิดสาย = 422 `goods_document_service_line` / `service_document_goods_line`
- ตรวจรับงาน: ไม่มีรายการบัญชี / สต็อก — บันทึกจำนวนที่รับงานต่อบรรทัดใบสั่งจ้าง (ค่าใช้จ่ายลงตอนซื้อบริการ)
- ซื้อตรง (ไม่ส่ง `order_id`): `supplier_id, price_includes_vat, lines[{item_id, quantity, unit_price, account_id?}]` (+ `warehouse_id` ฝั่งสินค้า) — ระบบสร้างใบสั่ง + ใบรับให้อัตโนมัติ (ใช้เลขที่)
- ซื้อบริการรับ `tax_invoice_no, tax_invoice_date` (ไม่บังคับ) = ผู้ขายออกใบกำกับมาพร้อมใบแจ้งหนี้ → ภาษีซื้อเกิดทันที
- `POST /supplier-service-invoices/{id}/tax-invoices {tax_invoice_no, tax_invoice_date, vat?}` บันทึกใบกำกับภาษีที่ได้รับ: Dr ภาษีซื้อ / Cr ภาษีซื้อยังไม่ถึงกำหนด (หลายใบได้, ไม่เกินยอดคงเหลือ, ใบสุดท้ายรับเศษ); `vat` ไม่ส่ง = `vat_suggested` (สัดส่วนที่จ่ายแล้วแต่ยังไม่ได้ใบกำกับ); `PATCH .../tax-invoices/{tiID} {"status":"cancelled"}` กลับรายการ
- response ซื้อบริการ: `vat_status` (none / claimed / undue / partial), `vat_claimed`, `vat_undue`, `vat_suggested`, `tax_invoices[]`
- **มัดจำจ่ายผู้ขาย** (`purchasing.deposit`, PD — `purchasing.deposit:read|post`): `GET`, `POST /supplier-deposits`; `GET /supplier-deposits/open?supplier_id=` (จ่ายครบแล้วและยังหักได้ — `remaining_amount`); `GET`, `PATCH /supplier-deposits/{invoiceID}` (`{"status":"cancelled"}`); `POST /supplier-deposits/{id}/tax-invoices`, `PATCH .../tax-invoices/{tiID}` เหมือนซื้อบริการ
  - `POST /supplier-deposits {order_id, date, invoice_no?, invoice_date?, amount, tax_invoice_no?, tax_invoice_date?, description?}` — ไม่มีบรรทัด; ยอด VAT ตามเงื่อนไขใบสั่ง; ครบกำหนด = วันที่ลงบัญชี; ต้องตั้ง `deposit_account_id` ก่อน
  - ซื้อสินค้า / ซื้อบริการ (รวมซื้อตรง) รับ `deposits: [{deposit_id, amount}]` (ฐานก่อน VAT, ห้ามซ้ำ) — response มี `deposits [{document {id, document_no}, amount, vat}]` (มัดจำ: ใบที่หัก; ใบแจ้งหนี้: มัดจำที่หัก), แถวรายการมี `deposit_base`, `deposit_vat`, มัดจำมี `deposit_applied`, `deposit_remaining`
  - error 422: `deposit_not_usable`, `deposit_not_paid`, `deposit_over_applied`, `deposit_exceeds_amount`, `deposit_applied`
- ใบลดหนี้ผู้ขายใช้ได้ทั้ง 2 สาย (`invoice_kind`, `vat_kind`); ซื้อบริการลดได้เฉพาะลดราคา — ภาษีที่ยังไม่ถึงกำหนดลดที่บัญชีภาษีซื้อยังไม่ถึงกำหนด
- ค่าตั้ง: `undue_input_vat_account_id` (1107020000), `service_expense_account_id` (ค่าเริ่มต้นตามประเภทธุรกิจ)
- รายงาน: `input-vat` (`kind`: invoice / service_invoice_with_tx / tax_invoice / credit_note — นับเฉพาะที่ได้รับใบกำกับแล้ว), `undue-input-vat?end_date=`, `outstanding-work-orders`; การเงินจ่ายเงินเห็นใบค้างจ่าย `kind` goods / service

## 4.9 Endpoint — sales

| Resource | Path | Filter เพิ่ม | สิทธิ์ |
|---|---|---|---|
| ค่าตั้ง | `GET`, `PUT /sales-settings` | — | `sales.settings:read\|manage` |
| ลูกค้า | `/customers[/{customerID}]` | `status, price_group_id` | `sales.customer:read\|manage` |
| กลุ่มราคา | `/price-groups[/{groupID}]` | `status`; sort `code, name` | `sales.price:read\|manage` |
| ราคาขาย | `/prices[/{priceID}]`; `GET /prices/lookup?customer_id=&date=&item_ids=a,b&price_includes_vat=&vat_rate=` | `item_id, price_group_id, customer_id, date` (มีผล ณ วันที่); sort `valid_from` (default ใหม่ก่อน), `created_at` | `sales.price:read\|manage`; lookup = `sales.price:read` หรือสิทธิ์ทำใบเสนอราคา / ใบสั่งขาย / ขาย |
| ใบเสนอราคา | `GET`, `POST /quotations`; `GET`, `PUT`, `PATCH`, `DELETE /quotations/{quotationID}` | `status, customer_id, item_id, start_date, end_date` | `sales.quotation:read\|manage` |
| ใบสั่งขาย | `GET`, `POST /sales-orders`; `GET`, `PUT`, `PATCH`, `DELETE /sales-orders/{orderID}` | เหมือนใบเสนอราคา | `sales.order:read\|manage`; `PATCH {"status":"approved"}` ต้องมี `sales.order:approve` |
| ขายสินค้า (IV: ใบส่งของ / ใบแจ้งหนี้ / ใบกำกับภาษี) | `GET`, `POST /sales-invoices`; `GET`, `PATCH /sales-invoices/{invoiceID}` | `status, customer_id, order_id, start_date, end_date` | `sales.invoice:read\|post` |
| ขายบริการ (SV: ใบแจ้งหนี้) | `GET`, `POST /service-invoices`; `GET`, `PATCH /service-invoices/{invoiceID}`; `POST /service-invoices/{invoiceID}/tax-invoice` | เหมือนขายสินค้า | `sales.invoice:read\|post` |
| รับเงินมัดจำ (DP: ใบรับเงินมัดจำ / ใบกำกับภาษี) | `GET`, `POST /sales-deposits`; `GET /sales-deposits/open?customer_id=`; `GET`, `PATCH /sales-deposits/{invoiceID}` | เหมือนขายสินค้า | `sales.invoice:read\|post` |
| ใบวางบิล (BN) | `GET`, `POST /billing-notes`; `GET`, `PATCH /billing-notes/{billingNoteID}` | `status` (open,paid,cancelled), `customer_id, start_date, end_date` | `sales.billing_note:read\|manage` |
| ใบลดหนี้ | `GET`, `POST /sales-credit-notes`; `GET`, `PATCH /sales-credit-notes/{creditNoteID}` | `status, customer_id, invoice_id, start_date, end_date` | `sales.invoice:read\|post` |
| ลูกหนี้ยกมา | `GET`, `POST /sales-openings`; `POST /sales-openings/import`; `GET`, `PATCH /sales-openings/{invoiceID}` (`{"status":"cancelled"}` — ยังไม่รับเงิน) | `status, customer_id, start_date, end_date, q` | `sales.invoice:read\|post` |

- ลูกค้า / ผู้ขาย: ที่อยู่ส่งเป็น `address_detail` ตามแบบกรมสรรพากร `{building, room_no, floor_no, village, house_no, moo, soi, yaek, street, sub_district, district, province, postal_code}` ("-" = ว่าง, รหัสไปรษณีย์ 5 หลัก, ผิด = 400 `invalid_address`); response มี `address` = ข้อความที่ประกอบแล้ว (กรุงเทพฯ ใช้ แขวง / เขต) ใช้พิมพ์ใบกำกับภาษีและเก็บ snapshot ในเอกสารการเงิน

- **เลขผู้เสียภาษี 1 เลข = 1 รหัส** (ลูกค้า / ผู้ขาย, เฉพาะที่ไม่ว่าง): unique index `uq_sal_customers_tax_id` / `uq_pur_suppliers_tax_id` — ซ้ำ = 409 `tax_id_already_belongs_to_another_customer` / `..._supplier` (message มีรหัสเดิม)
- **สาขา**: `branch_no` / `address_detail` ของลูกค้า = สาขาหลัก; สาขาอื่น `branches: [{branch_no, name, address_detail}]` (PUT แทนที่ทั้งชุด — ไม่ส่ง = ไม่มีสาขาอื่น; response มี `address` และส่งเฉพาะ GET รายตัว); เลขสาขาซ้ำ (รวมสาขาหลัก) = 400 `duplicate_customer_branch_number`
- ใบเสนอราคา / ใบสั่งขายรับ `customer_branch_no` (ว่าง = สาขาหลัก; ไม่มีในลูกค้า = 422 `customer_branch_not_found`) — ใบสั่งขายจากใบเสนอราคาใช้สาขาตามใบเสนอราคา
- ใบแจ้งหนี้ / ใบกำกับภาษีมี `bill_to {name, tax_id, branch_no, address}` = ผู้ซื้อ ณ วันออก (สาขาตามใบสั่งขาย) — แก้ทะเบียนลูกค้าภายหลังไม่กระทบ; รายงานภาษีขายใช้ค่านี้
- **ราคาขาย**: `POST {item_id, price_group_id | customer_id, unit_price, price_includes_vat, valid_from, valid_to?}`; `PUT` แก้ได้เฉพาะ `unit_price, price_includes_vat, valid_from, valid_to` (ส่ง item / ผู้ใช้ราคา = 400); ทั้งสองหรือไม่มีเลย = 400 `price_must_be_for_either_a_price_group_or_a_customer`; กลุ่มปิดใช้งาน = 422 `price_group_is_inactive`; lookup ตอบ `[{item_id, unit_price, source: customer|group}]` (แปลง VAT ตามเอกสารแล้ว; ไม่มีราคา = ไม่อยู่ในผล); ลูกค้ามี `price_group {id, code, name} | null`
- **ส่วนลดท้ายบิล**: ใบเสนอราคา / ใบสั่งขาย / ขายสินค้า / ขายบริการรับ `discount_kind` + `discount_value` (ใบสั่งขายจากใบเสนอราคาไม่รับ — ใช้ของใบเสนอราคา); response มี `discount {kind, value, amount, subtotal}` และบรรทัดมี `discount`; ผิดรูปแบบ = 400 `invalid_discount`, เกินยอด = 422 `discount_exceeds_the_document_amount`
- **ใบลดหนี้** (`sales.credit_note`, CN — ม.86/10): `POST {invoice_id, date, kind: return|allowance, reason, description?, warehouse_id?, lines:[{invoice_line_no, quantity?, unit_price?, amount?}]}`
  - ลงบัญชีทันที: Dr รับคืน / ส่วนลด (`sales_returns_account_id` หรือบัญชีรายได้ของบรรทัด) + Dr ภาษีขาย / Cr ลูกหนี้; รับคืนสินค้า stock เข้าคลังที่ต้นทุนเดิม (perpetual: Dr สินค้าคงเหลือ / Cr ต้นทุนขาย)
  - ตัดยอดค้างของใบแจ้งหนี้เหมือนรับเงิน (ไม่เกินยอดค้าง) — aging / ใบค้างรับ / วงเงินเครดิต / dashboard หักให้อัตโนมัติ; ใบแจ้งหนี้ที่มีใบลดหนี้ยกเลิกไม่ได้
  - detail มี `original_totals`, `credited_before`, `correct_totals` (มูลค่าเดิม / ที่ถูกต้อง) ใช้พิมพ์ใบลดหนี้; ใบแจ้งหนี้มี `credited_amount` และต่อบรรทัด `line_no`, `returned_quantity`, `credited_amount`; `received_amount` = รับเงินจริงเท่านั้น
  - รายงาน `output-vat`: ใบลดหนี้เป็นแถวติดลบ (`kind: credit_note`, `reference_no` = ใบกำกับเดิม)

### ค้นหาผู้จดทะเบียน VAT (กรมสรรพากร — module `taxregistry`)

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET | `/companies/{companyID}/vat-registrants?tax_id=&branch_no=` | `sales.customer:manage` หรือ `purchasing.supplier:manage` | ค้นจากระบบผู้ประกอบการจด VAT ของกรมสรรพากร (ไม่บันทึกอะไร) — ตอบ `[{tax_id, branch_no, branch_name, name, tax_type, phone, vat_registered_on, address, address_detail}]` สำนักงานใหญ่ก่อน; ไม่พบ = 404 `vat_registrant_not_found`; ระบบสรรพากรติดต่อไม่ได้ / ช้าเกิน 10 วินาที = 503 `vat_registry_unavailable` |

- ใบเสนอราคา `PATCH` รับ `sent` / `accepted` / `rejected`; ใบสั่งขาย `PATCH` รับ `approved` / `closed` / `cancelled` (approved ตอบ `warnings`)
- เอกสารขายไม่มี draft — `POST` = ลงบัญชีทันที; `PATCH` รับเฉพาะ `{"status":"cancelled"}`; ไม่มีใบส่งของแยก (`/deliveries` และสิทธิ์ `sales.delivery:*` ถูกลบ — บทบาทเดิมถูกถอดสิทธิ์ตอน migrate)
- **จุดเกิดภาษี / ประเภทธุรกิจ** (ตัดสินใจ 2026-11-26): ขายสินค้า = ภาษีขายตามวันที่ใบ, ขายบริการ = ภาษีขายยังไม่ถึงกำหนด (`undue_output_vat_account_id`) จนรับเงินที่ finance / ออกใบกำกับก่อนรับเงิน; ซื้อขาย / ผลิต ออก IV, บริการ / ก่อสร้าง ออก SV — อีกชนิด = 422 `document_not_available_for_business_type` (อ่าน / ยกเลิกได้); เงินเข้าทั้งหมดรับที่ finance (`POST /receipts`)
- ค่าตั้งขายเพิ่ม `undue_output_vat_account_id` (2102020900) / `deposit_account_id` (2102021000) — ตั้งให้อัตโนมัติตอนสร้างบริษัททุกประเภท; เอกสารที่ต้องใช้แต่ไม่ได้ตั้ง = 422 `sales_settings_are_incomplete`
- response เอกสารขาย: `kind` (invoice / service_invoice / deposit), `order {id, order_no}`, `bill_to`, `lines[].item.type` (service / stock / non_stock), `lines[].service`, `totals`, `deposit_deducted`, `received_amount`, `credited_amount`, `outstanding`, `vat_status` (output / undue / partial), `vat_recognized`, `vat_undue`, `tax_invoice {no, date} | null`, `deposits_applied [{deposit {id, document_no}, amount, vat}]`, `vat_recognitions [{kind: receipt|tax_invoice, document {id, document_no}, date, base, vat}]`; มัดจำเพิ่ม `deposit_remaining`, `applied_amount`
- ใบลดหนี้มี `vat_kind` (output / undue) และ `invoice.kind`; ใบลดหนี้ของ SV ที่ภาษียังไม่ถึงกำหนดลด Dr ภาษีขายยังไม่ถึงกำหนด (ไม่อยู่ใน `output-vat`)

```jsonc
// POST /sales-orders จากใบเสนอราคา (ไม่ส่ง customer_id / lines)
{ "quotation_id": "…", "date": "2026-03-05" }
// POST /sales-invoices (ขายสินค้า) จากใบสั่งขาย — ตัดสต็อกเสมอ (warehouse_id บังคับเมื่อมีสินค้า stock)
{ "order_id": "…", "date": "2026-03-07", "warehouse_id": "…",
  "lines": [ { "order_line_no": 1, "quantity": "5" }, { "order_line_no": 2, "quantity": "1" } ] }
// POST /service-invoices (ขายบริการ) ออกตรง — vat_rate ไม่ส่ง = ตามค่าตั้ง; deposits = มัดจำที่หัก (ฐานก่อน VAT, ต้องรับเงินครบแล้ว)
{ "customer_id": "…", "customer_branch_no": "", "date": "2026-03-22", "price_includes_vat": false,
  "lines": [ { "item_id": "<บริการ>", "description": "", "quantity": "1", "unit_price": "1000" } ],
  "deposits": [ { "deposit_id": "…", "amount": "300" } ] }
// POST /service-invoices/{id}/tax-invoice — ใบกำกับภาษีก่อนรับเงิน (TX): ภาษีที่เหลือทั้งหมดถึงกำหนด; ซ้ำ = 422
{ "date": "2026-03-16" }
// POST /sales-deposits — amount ตาม price_includes_vat; order_id (ไม่บังคับ) = ลูกค้า / VAT ตามใบสั่งขาย
{ "customer_id": "…", "customer_branch_no": "", "order_id": null, "date": "2026-03-20", "description": "มัดจำงาน", "amount": "300", "price_includes_vat": false }
// GET /sales-deposits/open?customer_id= — มัดจำที่รับเงินครบแล้วและยังหักได้
[ { "id": "…", "document_no": "DP2026-000001", "date": "2026-03-20", "vat_rate": "7", "base": "300", "vat": "21", "remaining_amount": "300" } ]
// POST /billing-notes — ใบที่วางบิลไม่ได้ (ลูกค้าอื่น / ไม่ค้าง / อยู่ในใบวางบิลอื่นที่เปิด) = 422 invoice_cannot_be_put_on_this_billing_note
{ "customer_id": "…", "date": "2026-03-25", "due_date": "2026-04-05", "description": "", "invoice_ids": ["…", "…"] }
// response: { id, document_no, date, due_date, customer, status: open|paid|cancelled, total, outstanding, description,
//             invoices: [ { id, document_no, kind, date, due_date, gross, outstanding } ] }
```

| `book` (`sales.report:read`) | parameter | ผลลัพธ์ |
|---|---|---|
| `outstanding-sales-orders` | `customer_id, item_id, q, sort, page, page_size` | บรรทัดค้างออกเอกสารขาย (`to_invoice`; `to_deliver` เท่ากัน — ไม่มีใบส่งของแยก) |
| `ar-aging` | `end_date` (บังคับ), `customer_id, q, page, page_size` | ยอดค้างต่อลูกค้า (หักยอดรับถึงวันที่) แยกช่วงอายุ + `totals` |
| `output-vat` | `start_date, end_date` (บังคับ), `customer_id, sort, page, page_size` | เฉพาะเอกสารที่ภาษีเกิดแล้ว — `kind`: `invoice` / `deposit` (ตามวันที่ใบ, หักภาษีมัดจำที่หัก), `tax_invoice` (`document_id` = SV), `receipt` (`document_id` = ใบรับเงิน), `credit_note` (vat_kind output, ติดลบ); `reference_no` / `reference_id` = เอกสารต้นทาง; ฐาน + ภาษี + ยอดรวม |
| `undue-output-vat` | `end_date` (บังคับ), `customer_id, page, page_size` | SV ที่ภาษียังไม่ถึงกำหนด ณ วันที่: `rows [{invoice, date, customer, gross, vat_total, vat_recognized, vat_undue}]`, `totals` |

หมวดสินค้า / สินค้า รับ `revenue_account_id` เพิ่ม

## 4.10 Endpoint — finance (การเงิน)

เงินเข้า-ออกทั้งหมดทำผ่านการเงิน (ตัดสินใจ 2026-11-23) — ใบเสร็จรับเงินย้ายมาจาก sales, ใบจ่ายชำระ / ประเภทภาษีหัก ณ ที่จ่าย / ภ.ง.ด. ย้ายมาจาก purchasing, ทะเบียนเงินจาก cashbank

| Resource | Path | Filter เพิ่ม | สิทธิ์ |
|---|---|---|---|
| ค่าตั้ง | `GET`, `PUT /finance-settings` | — | `finance.settings:read\|manage` |
| ทะเบียนเงินสด / ธนาคาร | `/cash-accounts[/{cashAccountID}]` | `type` (cash,bank), `status` | `finance.cash_account:read\|manage` |
| ประเภทภาษีหัก ณ ที่จ่าย | `/withholding-tax-types[/{whtTypeID}]` | `status` | `finance.settings:read\|manage` |
| ประเภทภาษีสำหรับหน้าจ่ายเงิน | `GET /payments/wht-types` | (เฉพาะ active) | `finance.payment:read` |
| รับเงิน | `GET`, `POST /receipts`; `GET`, `PATCH /receipts/{receiptID}` | `kind` (customer,supplier_refund,other), `status, party_id, cash_account_id, start_date, end_date`; sort `date\|document_no` | `finance.receipt:read\|post` |
| เอกสารขายค้างรับ | `GET /receipts/open-invoices?customer_id=&billing_note_id=` | `billing_note_id` = เฉพาะใบในใบวางบิล; ไม่ส่ง = ต่อท้ายเครดิตคงเหลือของลูกค้า (`kind: credit`) | `finance.receipt:read` |
| เครดิตของผู้ขาย | `GET /receipts/supplier-credits?supplier_id=` | (หน้ารับเงินคืนจากผู้ขาย) | `finance.receipt:read` |
| จ่ายเงิน | `GET`, `POST /payments`; `GET`, `PATCH /payments/{paymentID}` | `kind` (supplier,customer_refund,other,petty_cash,contractor,payroll) + เหมือนรับเงิน | `finance.payment:read\|post` |
| ใบแจ้งหนี้ซื้อค้างจ่าย | `GET /payments/open-invoices?supplier_id=` | ต่อท้ายเครดิตคงเหลือของผู้ขาย (`kind: credit`) | `finance.payment:read` |
| เครดิตของลูกค้า | `GET /payments/customer-credits?customer_id=` | (หน้าจ่ายคืนเงินลูกค้า) | `finance.payment:read` |

- **เครดิตของคู่ค้า** (2026-12-05): ใบลดหนี้ขาย / ซื้อเกินยอดค้างได้ (ไม่เกินที่เหลือของบรรทัด) — ส่วนเกินเป็นเครดิต; บรรทัด `{"invoice_id": "<id เครดิต>", "credit": true, "amount"}` — ใบรับชำระหนี้ / ใบจ่ายชำระหนี้ = หักกลบ (ยอดเอกสาร = ใบแจ้งหนี้ − เครดิต + `excess`), `supplier_refund` / `customer_refund` = มีแต่บรรทัดเครดิต; `excess` (รับ / จ่ายเกินยอด) เฉพาะ kind customer / supplier → เครดิตใหม่; ยอดสุทธิ 0 (หักกลบพอดี) = `methods: []`; ยกเลิกเอกสารที่สร้างเครดิตซึ่งถูกใช้แล้ว = 422 `credit_has_been_used;_cancel_the_documents_that_use_it_first`; response มี `excess`, `lines[].credit`
| โอนเงินระหว่างบัญชี | `GET`, `POST /cash-transfers`; `GET`, `PATCH /cash-transfers/{transferID}` | `status, cash_account_id, start_date, end_date` | `finance.transfer:read\|post` |

- เอกสารไม่มี draft — `POST` = ลงบัญชีทันที; `PATCH {"status":"cancelled"}` = กลับรายการ ณ วันที่เดิม (งวดต้องเปิด) และคืนยอดค้างให้ใบแจ้งหนี้
- เลขที่: `finance.receipt` (RV), `finance.payment` (PV), `finance.transfer` (TF) — ตั้งรูปแบบได้ที่ `document-numberings`
- สมุดรายวัน: `receipt_journal_id` / `payment_journal_id` / `transfer_journal_id` ของค่าตั้งการเงิน (ไม่ได้ตั้ง = 422 `finance_settings_are_incomplete`)
- บัญชีลูกหนี้ / เจ้าหนี้มาจากค่าตั้งขาย / จัดซื้อ (เจ้าของบัญชีคุม) — การเงินขอผ่าน `sales.SettleReceivables` / `purchasing.SettlePayables` ใน transaction เดียวกัน; กฎของขาย / จัดซื้อ (เกินยอดค้าง ฯลฯ) ตอบ 422 `rejected`
- **รับเงินขายบริการ (ม.78/1)**: sales คืนภาษีที่ถึงกำหนดตามสัดส่วนที่รับ (ยอดตัดหนี้รวมภาษีถูกหัก / ยอดค้างก่อนรับ; รับครบ = ส่วนที่เหลือ) — ใบรับเงินลง Dr ภาษีขายยังไม่ถึงกำหนด / Cr ภาษีขายในรายการเดียวกัน; response ใบรับเงินมี `tax_invoice` (พิมพ์ "ใบเสร็จรับเงิน / ใบกำกับภาษี"), `vat_lines [{invoice, base, vat}]`, `lines[].invoice_kind / vat_base / vat`; open-invoices มี `kind`, `vat_undue`, `tax_invoice`; `POST /receipts` รับ `billing_note_id` (อ้างอิงเท่านั้น ไม่บันทึก)
- คู่ค้า ณ วันเอกสาร (ชื่อ เลขผู้เสียภาษี สาขา ที่อยู่ ประเภทผู้มีเงินได้) เก็บติดเอกสาร — รายงานภาษีไม่ต้องอ่านทะเบียนข้าม module
- จ่ายเงินที่หักภาษี ณ ที่จ่ายต้องรู้เลขผู้เสียภาษีและประเภท (`individual` = ภ.ง.ด.3, `juristic` = ภ.ง.ด.53) — ผู้ขายใช้ข้อมูลทะเบียน, จ่ายเงินอื่นกรอกใน `payee`
- **หนังสือรับรองการหักภาษี ณ ที่จ่าย (50 ทวิ)**: ใบจ่ายที่มีภาษีหักได้ `wht_certificate_no` (`finance.wht_certificate`, WT) ใน transaction เดียวกัน; ประเภทภาษีหัก ณ ที่จ่ายมี `income_type` = ช่องในแบบ (`40_1, 40_2, 40_3, 40_4a, 40_4b, 3_tres, other`; ของเดิม = `3_tres`); หน้าเว็บพิมพ์ 2 ฉบับจากข้อมูลใบจ่าย

```jsonc
// PUT /finance-settings
{ "receipt_journal_id": "<CRJ>", "payment_journal_id": "<CDJ>", "transfer_journal_id": "<GEN>",
  "wht_received_account_id": "…", "wht_pnd3_account_id": "…", "wht_pnd53_account_id": "…",
  // บัญชีเริ่มต้นของการบันทึกบัญชีจากรายการธนาคาร (หน้าเว็บเลือกให้ — backend ไม่บังคับ); บริษัทใหม่ได้ 5310010000 / 4201000000
  "bank_fee_account_id": "…", "interest_income_account_id": "…" }
// POST /receipts — รับชำระหนี้: wht = ภาษีที่ลูกค้าหัก (ไม่ส่ง = 0); ยอดรวม methods = ยอดรวม lines - wht
{ "kind": "customer", "customer_id": "…", "date": "2026-03-20",
  "lines": [ { "invoice_id": "…", "amount": "321", "wht": "9" } ],
  "methods": [ { "cash_account_id": "…", "amount": "312", "reference": "" } ] }
// POST /receipts — รับชำระหนี้หักกลบเครดิต + รับเกินยอด 50 (เป็นเครดิตใหม่): methods = 1070 - 10.7 + 50
{ "kind": "customer", "customer_id": "…", "date": "2026-03-23", "excess": "50",
  "lines": [ { "invoice_id": "…", "amount": "1070" }, { "invoice_id": "<id เครดิต>", "credit": true, "amount": "10.7" } ],
  "methods": [ { "cash_account_id": "…", "amount": "1109.3" } ] }
// POST /payments — จ่ายคืนเงินลูกค้า (Dr ลูกหนี้ / Cr เงิน); รับเงินคืนจากผู้ขาย = POST /receipts kind supplier_refund + supplier_id
{ "kind": "customer_refund", "customer_id": "…", "date": "2026-03-25",
  "lines": [ { "invoice_id": "<id เครดิต>", "credit": true, "amount": "50" } ], "methods": [ { "cash_account_id": "…", "amount": "50" } ] }
// POST /receipts — รับเงินอื่น
{ "kind": "other", "date": "2026-04-01", "payer": { "name": "ธนาคาร" },
  "lines": [ { "account_id": "<ดอกเบี้ยรับ>", "description": "ดอกเบี้ย", "amount": "12.50" } ], "methods": [ … ] }
// POST /payments — จ่ายชำระหนี้: ภาษีคำนวณจากยอดก่อน VAT ตามสัดส่วนที่จ่าย, อัตรา ณ วันจ่าย
{ "kind": "supplier", "supplier_id": "…", "date": "2026-03-10",
  "lines": [ { "invoice_id": "…", "amount": "5350", "wht_type_id": "…" }, { "invoice_id": "…", "amount": "2675" } ],
  "methods": [ { "cash_account_id": "<เงินสด>", "amount": "2000" }, { "cash_account_id": "<ธนาคาร>", "amount": "5875", "reference": "CHQ-001" } ] }
// POST /payments — จ่ายเงินอื่น หัก ณ ที่จ่าย (ฐาน = ยอดจ่าย)
{ "kind": "other", "date": "2026-03-12", "payee": { "name": "นาย ก", "tax_id": "1101700000000", "tax_type": "individual" },
  "lines": [ { "account_id": "<ค่าบริการ>", "amount": "2500", "wht_type_id": "…" } ], "methods": [ { "cash_account_id": "…", "amount": "2425" } ] }
// POST /cash-transfers
{ "date": "2026-04-02", "from_cash_account_id": "<เงินสด>", "to_cash_account_id": "<ธนาคาร>", "amount": "500", "reference": "DEP-1" }
```

| `book` (`finance.report:read`) | parameter | ผลลัพธ์ |
|---|---|---|
| `withholding-tax` | `start_date, end_date` (บังคับ), `form` (pnd3 / pnd53), `party_id, sort` (date, document_no, party_name), `page, page_size` | บรรทัดใบจ่ายที่หักภาษี: ผู้รับเงิน (ชื่อ เลขผู้เสียภาษี สาขา ที่อยู่), `tax_form`, ประเภท, อัตรา, ฐาน, ภาษี; `total_base`, `total_wht` |
| `withholding-tax-received` | `start_date, end_date` (บังคับ), `party_id, sort, page, page_size` | ใบรับที่ลูกค้าหัก ณ ที่จ่าย: ฐาน (ยอดตัดหนี้), ภาษีถูกหัก + ยอดรวม |
| `vat-summary` | `start_date, end_date` (บังคับ) | สรุป ภ.พ.30: `output` / `input` = `{base, tax, documents}` (ใบกำกับหักใบลดหนี้ — ขอผ่าน `sales.OutputVat` / `purchasing.InputVat`), `net_tax`, `payable`, `refundable` |

### ยื่นภาษีรายเดือน (ภ.ง.ด.3 / 53 / ภ.พ.30) และทะเบียนการยื่น

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET | `/tax-forms/overview?year=` | `finance.report:read` | 12 เดือน x `pnd3` / `pnd53` / `pp30`: `{amount, payees, computed, filing}`; `pp30.amount` ติดลบ = ชำระเกิน; `computed=false` = เดือนในอนาคต; `can_see_filings` (มี `finance.tax_filing:read`) |
| GET | `/tax-forms/withholding?form=pnd3\|pnd53&month=YYYY-MM` | `finance.report:read` | `{form, month, summary {payees, lines, base, wht}, lines[], filing}` — บรรทัด: `seq, payment_id, document_no, certificate_no, date, tax_id, branch_no, name, address, income_type, wht_type_name, rate, base, wht, condition` |
| GET | `/tax-forms/withholding/export?form=&month=` | `finance.report:read` | `text/plain; charset=utf-8` ไฟล์ใบแนบ (ดูด้านล่าง) |
| GET | `/tax-forms/pp30?month=` | `finance.report:read` | `{month, sales, zero_rated, exempt, purchases, carry_in, net, payable, overpaid, prev_filed, filing}` — `sales` / `purchases` = `{base, tax, documents}` |
| GET | `/tax-forms/vat-report?kind=output\|input&month=` | `finance.report:read` | `{kind, month, rows[{seq, date, document_no, party_name, tax_id, branch_no, base, tax}], base, tax}` — ภาษีซื้อ = จัดซื้อ + เงินสดย่อย (เลขที่ = ใบกำกับของผู้ขาย) เรียงวันที่ / เลขที่ |
| GET | `/tax-filings?year=&form=&status=` | `finance.tax_filing:read` | เรียงเดือน / แบบ (ไม่แบ่งหน้า — ไม่เกิน 36 รายการ / ปี) |
| POST | `/tax-filings` | `finance.tax_filing:manage` | `{form, month, filed_date, amount, surcharge?, penalty?, carry_forward?, reference?, note?, payment_id?}` — ซ้ำเดือน / แบบ = 409; `carry_forward` เฉพาะ `pp30` และใช้คู่กับ `amount` = 0; วันที่ยื่นต้องไม่ก่อนเดือนภาษี |
| PATCH | `/tax-filings/{id}` `{"status":"cancelled"}` | `finance.tax_filing:manage` | ยกเลิกบันทึก (ยื่นใหม่ของเดือนเดิมได้) |

- บันทึกการยื่นไม่ลงบัญชี / ไม่จ่ายเงิน — จ่ายภาษีด้วยใบจ่ายเงินอื่น (`payment_id` อ้างอิงได้)
- query: ใบแนบ 1 query (`DENSE_RANK` ต่อใบจ่าย = ลำดับที่); ภาพรวม = ภาษีหัก ณ ที่จ่ายทั้งปี 1 query (GROUP BY เดือน) + ทะเบียนการยื่น 2 + ภ.พ.30 เดือนละ 3 query (ยอดอยู่คนละ module: sales / purchasing / เงินสดย่อย — ไม่อ่านตารางข้าม module; เฉพาะเดือนที่ถึงแล้ว)
- ใบจ่าย (`GET /payments/{id}`) มี `wht_form_seq` = ลำดับที่ในใบแนบของเดือน (0 = ไม่มีภาษีหัก / ยกเลิก) — 50 ทวิ พิมพ์ในช่อง "ลำดับที่ในแบบ"
- **ไฟล์ส่งออกใบแนบ** — 1 บรรทัด / 1 บรรทัดใบจ่าย, ไม่มีหัวคอลัมน์, ขึ้นบรรทัด CRLF, จำนวนเงินทศนิยม 2 ตำแหน่ง:
  `ลำดับที่|เลขประจำตัวผู้เสียภาษี|สาขา|ชื่อ|ที่อยู่|วันที่จ่าย (วว/ดด/ปปปป พ.ศ.)|ประเภทเงินได้ (40_1 … 3_tres / other)|อัตรา|จำนวนเงินที่จ่าย|ภาษีที่หัก|เงื่อนไข (1 = หัก ณ ที่จ่าย)`

### กระทบยอดธนาคาร (`finance.reconciliation:read` / `:manage`)

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET | `/bank-reconciliations/workspace?cash_account_id=&period=YYYY-MM` | read | ไม่ระบุ `period` = เดือนถัดจากเดือนที่ปิดล่าสุด (ไม่เคยปิด = เดือนปัจจุบัน); เดือนที่ปิดแล้ว = 422 — `{cash_account, period, end_date, latest, last_imported_balance, totals, statement[], book[], matches[]}`; `statement` / `book` = รายการค้าง ณ สิ้นเดือน (`match` ไม่ใช่ null = จับคู่ในเดือนหลัง) |
| POST | `/bank-reconciliations/auto-match` | manage | `{cash_account_id, period}` → `{matched}` |
| POST | `/bank-reconciliations` | manage | ปิดกระทบยอด `{cash_account_id, period, statement_balance}` → เอกสาร (201) |
| GET | `/bank-reconciliations?cash_account_id=&year=&status=&sort=period\|closed_at&page=&page_size=` | read | รายการเอกสาร + `cash_account`, `totals`, `item_count` |
| GET | `/bank-reconciliations/{id}` | read | + `items[]` (side `book` / `statement`) |
| POST | `/bank-reconciliations/{id}/reopen` | manage | เฉพาะเดือนล่าสุดที่ปิด |
| POST / PUT / DELETE | `/bank-statement-lines` `/bank-statement-lines/{id}` | manage | `{cash_account_id, date, amount, description?, reference?, balance?}` — บรรทัดที่จับคู่แล้ว = 409; อยู่ในเดือนที่ปิด = 422 |
| GET / POST | `/bank-statement-imports?cash_account_id=` | read / manage | POST `{cash_account_id, file_name, format?, lines[]}` (ไม่เกิน 20,000 บรรทัด) → `{import, imported, skipped}`; `format` บันทึกเป็นรูปแบบของบัญชี |
| DELETE | `/bank-statement-imports/{id}` | manage | มีบรรทัดที่จับคู่ / อยู่ในเดือนที่ปิด = 422 |
| GET | `/bank-import-formats/{cashAccountID}` | read | `null` = ยังไม่เคยบันทึก |
| GET | `/bank-reconciliation-openings/{cashAccountID}` | read | ยอดยกมาสำหรับกระทบยอด `{id, cash_account, date, statement_balance, items[{id, date, description, reference, amount, match}], items_total, book_balance, difference, editable, …}` — `null` = ยังไม่ตั้ง; `book_balance` คำนวณตอนอ่าน (ณ วันยกมา) |
| GET | `/bank-reconciliation-openings/{cashAccountID}/book-balance?date=` | read | `{date, book_balance}` — ยอดตามบัญชี ณ วันที่ (ใช้ในฟอร์มก่อนบันทึก) |
| PUT | `/bank-reconciliation-openings/{cashAccountID}` | manage | แทนที่ทั้งก้อน `{date, statement_balance, items[{date, description?, reference?, amount}]}` (amount: + เงินฝากระหว่างทาง / − เช็คค้างจ่าย, ≠ 0, วันที่ ≤ วันยกมา, ≤ 500) → 200; ไม่เท่ายอดบัญชี = 422; มีเดือนที่ปิดหลังวันยกมา = 422; รายการค้างจับคู่แล้ว = 409 |
| DELETE | `/bank-reconciliation-openings/{cashAccountID}` | manage | 204 / 404 `reconciliation_opening_not_found` — เงื่อนไขเดียวกับ PUT |
| POST | `/bank-statement-lines/{id}/entries` | manage | `{description?, lines[{account_id, debit?, credit?}]}` — สร้างรายการบัญชี (บัญชีธนาคารบรรทัดแรก) แล้วจับคู่ทันที → `{match_id, entry_id, entry_no}`; ไม่สมดุล = 422 `statement entry unbalanced`, บรรทัดผิด = 400, จับคู่แล้ว = 409; การจับคู่มี `entry: true` — `DELETE /bank-matches/{id}` ของการจับคู่นี้กลับรายการด้วย |
| POST / DELETE | `/bank-matches` `/bank-matches/{id}` | manage | `{cash_account_id, statement_line_ids[], opening_item_ids[] (รายการค้างยกมา), book_lines[{entry_id, line_no}]}` — ยอดไม่เท่า = 422, จับคู่ซ้ำ = 409 |

- ทุกการเขียนล็อกแถวทะเบียนธนาคาร (`SELECT … FOR UPDATE`) ใน transaction เดียว — การนำเข้า / จับคู่ / ปิดเดือนของบัญชีเดียวกันจึงเรียงกัน
- query หน้ากระทบยอด: ฝั่งบัญชี 1 query (ledger public API `BankLines`: บรรทัดถึงสิ้นเดือนที่ลงวันที่หลังเดือนที่ปิดล่าสุด OR ผ่านหลังเวลาปิด OR อยู่ในรายการค้างของเอกสารล่าสุด), การจับคู่ของบรรทัดเหล่านั้น 1 query ต่อ 5,000 บรรทัด, รายการธนาคารค้าง 1 query, การจับคู่ของเดือน 2 query (บรรทัดธนาคาร / บรรทัดบัญชีเป็น one-to-many แยกกัน), ยอดบัญชี 1 query, ยอดธนาคาร 1 query

### สิทธิ์เดิม

ตอนเริ่มโปรแกรม `identity.RenamePermissions` แปลงสิทธิ์ของบทบาทเดิม (ทำซ้ำได้): `cashbank.account:*` → `finance.cash_account:*`, `sales.receipt:*` → `finance.receipt:*`,
`purchasing.payment:*` → `finance.payment:*`; ผู้มี `purchasing.settings:*` / `purchasing.report:read` / `sales.report:read` ได้ `finance.settings:*` / `finance.report:read` เพิ่ม

## 4.11 Endpoint — manufacturing (ผลิต)

ใช้ได้เฉพาะบริษัทประเภท `manufacturing` — ประเภทอื่นตอบ 422 `the_manufacturing_app_is_available_only_to_manufacturing_companies`

| Resource | Path | Filter เพิ่ม | สิทธิ์ |
|---|---|---|---|
| ค่าตั้ง | `GET`, `PUT /manufacturing-settings` | — | `manufacturing.settings:read\|manage` |
| สูตรการผลิต | `GET`, `POST /boms`; `GET`, `PUT`, `DELETE /boms/{bomID}` | `q, item_id, status`; sort `code\|name\|updated_at` | `manufacturing.bom:read\|manage` |
| ใบสั่งผลิต | `GET`, `POST /production-orders`; `GET`, `PUT /production-orders/{orderID}` | `q, status, item_id, from, to`; sort `date\|document_no\|created_at` (ค่าเริ่มต้น `-date,-document_no`) | `manufacturing.order:read\|manage` |
| การทำงานของใบสั่งผลิต | `POST /production-orders/{orderID}/release`, `/issue`, `/return`, `/complete`, `/cancel` | — | `manufacturing.order:manage` |

```jsonc
// POST /boms, PUT /boms/{id} — แทนที่ทั้งก้อน; scrap_percent ไม่ส่ง = 0; account_id ไม่ส่ง = เครดิตบัญชีปันเข้างานในค่าตั้ง
{ "code": "FG-1", "name": "สูตรโต๊ะ", "item_id": "…", "output_quantity": "2", "status": "active", "is_default": true,
  "components": [ { "item_id": "…", "quantity": "4", "scrap_percent": "10" } ],
  "conversion_costs": [ { "description": "ค่าแรง", "account_id": null, "amount": "50" } ] }
// POST /production-orders — เลขที่ออกทันที (ชนิด manufacturing.production_order ค่าเริ่มต้น MO{fy}-{seq:6}, ตั้งรูปแบบได้ที่ /document-numberings)
{ "date": "2026-03-01", "item_id": "…", "bom_id": "…", "quantity": "4", "warehouse_id": "…",
  "planned_start": "2026-03-02", "planned_end": "2026-03-10", "description": "" }
// PUT /production-orders/{id} — draft เท่านั้น; body เดียวกัน + materials (ไม่ส่ง = คำนวณจากสูตรใหม่)
{ "...": "...", "materials": [ { "item_id": "…", "required_quantity": "9" } ] }
// POST /production-orders/{id}/issue | /return
{ "date": "2026-03-02", "lines": [ { "item_id": "…", "quantity": "12" } ] }
// POST /production-orders/{id}/complete
{ "date": "2026-03-05", "completed_quantity": "3" }
// POST /production-orders/{id}/cancel
{ "reason": "ผลิตผิดสเปก" }
```

- สูตร: `{id, code, name, item{id,code,name,uom}, output_quantity, status, is_default, components[{line_no, item, quantity, scrap_percent}], conversion_costs[{line_no, description, account{id,code,name}|null, amount}], created_at, updated_at}` (รายการไม่มี components / conversion_costs); รหัสซ้ำ / สูตรหลักที่ใช้งานอยู่ซ้ำของสินค้าเดียวกัน = 409; ลบสูตรที่มีใบสั่งผลิตอ้าง = 409
- ใบสั่งผลิต: `{id, document_no, date, item, bom{id,code,name}, quantity, warehouse{id,code,name}, planned_start, planned_end, status, description, materials[{line_no, item, required_quantity, issued_quantity, returned_quantity, net_quantity, cost}], conversion_cost, movements[{id, kind: issue|return|receipt, date, document_id, document_no, value, entry_no, cancelled}], costs{materials, conversion, total, unit_cost|null}, completed_quantity, completed_at, cancelled_at, cancel_reason, created_by, created_at}` — รายการมี `total_cost` แทน materials / movements / costs
  - `conversion_cost` = ค่าแรง / ค่าใช้จ่ายมาตรฐานตามจำนวนสั่ง; `costs.conversion` = ที่ปันเข้างานแล้ว (ตอนปิดงาน ตามจำนวนที่ผลิตได้); `unit_cost` = รวม / จำนวนที่ผลิตได้ (6 ตำแหน่ง)
  - `movements[].document_no` = เลขที่เอกสารสต็อกของ inventory (เบิก GI / รับเข้า GR); `entry_no` ว่าง = ปีบัญชีระบบสิ้นงวด (ไม่ลงบัญชี)
- ระบบบัญชีตามปีบัญชีของ inventory — **periodic (ค่าเริ่มต้นทุกประเภทธุรกิจ)**: สต็อก / ต้นทุน FIFO / ต้นทุนจริงของสินค้าสำเร็จรูปครบ ไม่มีรายการบัญชี; **perpetual**: เบิก Dr งานระหว่างผลิต / Cr สินค้าคงเหลือ, คืนกลับด้าน, ปิดงาน Dr สินค้าสำเร็จรูป / Cr งานระหว่างผลิต + Cr บัญชีปันเข้างาน (ดู 01-requirements MFG-08)
- 422: สถานะไม่ถูกต้อง (`production_order_is_not_a_draft` / `..._not_released`), วัตถุดิบไม่อยู่ในใบ, คืนเกินที่เบิกสุทธิ, วันที่ก่อนวันที่ใบสั่งผลิต, สต็อกไม่พอ / งวดปิด / สินค้าสำเร็จรูปถูกใช้แล้วตอนยกเลิก (`rejected_by_inventory…`), ค่าตั้งไม่ครบ (`manufacturing_settings_are_incomplete: wip_account_id`), สินค้าไม่มีบัญชีสินค้าคงเหลือ (perpetual)
- ค่าตั้ง: `GET` คืน `{journal_id, wip_account_id, conversion_account_id, default_warehouse_id, journal{id,code,name}, wip_account, conversion_account, default_warehouse}`; `PUT` ส่ง 4 id (ไม่ส่ง = ไม่ตั้ง) — บริษัทผลิตใหม่ได้ GEN / 1105050000 / 5065000000 ให้อัตโนมัติ

### รายงาน (`manufacturing.report:read`)

| `book` | parameter | ผลลัพธ์ |
|---|---|---|
| `production-cost` | `start_date, end_date` (บังคับ, วันที่ปิดงาน), `item_id, page, page_size` | ใบสั่งผลิตที่ปิดงาน: `order{id,document_no}, date, item, quantity, materials, conversion, total, unit_cost` + `totals{materials, conversion, total}` ทั้งช่วง |
| `material-usage` | เหมือน `production-cost` | ใบสั่งผลิต × วัตถุดิบ: `standard_quantity` (ปริมาณที่ต้องใช้ × จำนวนที่ผลิตได้ / จำนวนสั่ง), `actual_quantity` (เบิกสุทธิ), `variance_quantity`, `actual_cost`, `variance_value` (ผลต่าง × ต้นทุนเฉลี่ยที่เบิก) |
| `wip` | `end_date` (บังคับ), `page, page_size` | ใบที่ปล่อยผลิตแล้วแต่ยังไม่ปิดงาน ณ วันที่: `order, date, item, quantity, materials` (เบิก − คืนถึงวันที่) + `total` |

## 4.12 Endpoint — petty cash (เงินสดย่อย, ระบบ imprest)

เงินสดย่อยบันทึกเอกสารเท่านั้น — เงินออกจากบริษัทจริงเมื่อ **การเงิน** จ่ายคำขอ (`POST /payments` kind `petty_cash`) และการเงินเป็นผู้ลงบัญชี

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET / PUT | `/petty-cash-settings` | `petty_cash.fund:read` / `manage` | `input_vat_account_id` (ตั้งให้อัตโนมัติ = 1107090000 ตอนสร้างบริษัท) |
| GET / POST | `/petty-cash-funds` | `petty_cash.fund:read` / `manage` | `?q=&status=&sort=code\|name`; body `code, name, custodian_user_id` (ต้องเป็นสมาชิกบริษัท), `gl_account_id` (ไม่ส่ง = 1101010200), `imprest_amount, status` |
| GET / PUT | `/petty-cash-funds/{fundID}` | เหมือนบน | response มี `funded, cash_on_hand, pending_replenishment, requested`; แก้วงเงินได้จนกว่าจะตั้งวงเงิน (หลังจากนั้นใช้คำขอ `increase`) |
| GET / POST | `/petty-cash-vouchers` | `petty_cash.voucher:read` / `manage` | ใบสำคัญจ่าย (PCV) `?q=&fund_id=&status=&from=&to=&unrequested=true`; body `fund_id, date, payee{name,tax_id,branch_no}, description, lines[{account_id,description,amount}], vat_rate, price_includes_vat, tax_invoice{no,date}` — มี VAT ต้องมีใบกำกับภาษี |
| GET / PUT | `/petty-cash-vouchers/{voucherID}` | เหมือนบน | แก้ได้เฉพาะร่าง |
| POST | `/petty-cash-vouchers/{voucherID}/approve` | `petty_cash.voucher:approve` | กองทุนต้องตั้งวงเงินแล้วและเงินคงเหลือพอ |
| POST | `/petty-cash-vouchers/{voucherID}/cancel` | `petty_cash.voucher:manage` | ร่าง หรืออนุมัติแล้วที่ยังไม่อยู่ในคำขอ |
| GET / POST | `/petty-cash-replenishments` | `petty_cash.replenishment:read` / `post` | คำขอ (PCR) `kind`: `establish` (ยอด = วงเงิน), `increase` (+`amount`), `replenish` (+`voucher_ids`, ยอด = ผลรวมใบสำคัญจ่าย) |
| GET | `/petty-cash-replenishments/{requestID}` | `read` | มี `vouchers[]` และ `payment{document_id,document_no,date}` เมื่อการเงินจ่ายแล้ว |
| POST | `/petty-cash-replenishments/{requestID}/cancel` | `post` | เฉพาะที่ยังไม่จ่าย — ปลดใบสำคัญจ่ายกลับเป็นอนุมัติแล้ว |
| GET | `/payments/petty-cash-requests` | `finance.payment:manage` | (finance) คำขอที่รอจ่าย สำหรับฟอร์มจ่ายเงิน |
| POST | `/payments` kind `petty_cash` | `finance.payment:manage` | body `petty_cash_request_id, date, methods[]` — บรรทัดบัญชีมาจากคำขอในทรานแซกชันเดียวกัน: ตั้ง / เพิ่มวงเงิน = Dr บัญชีเงินสดย่อย; เบิกชดเชย = Dr ค่าใช้จ่ายรวมตามบัญชี (ก่อน VAT) + Dr ภาษีซื้อ; วันที่จ่ายต้องไม่ก่อนวันที่คำขอ; ยกเลิกใบจ่าย = คำขอกลับเป็นรอจ่าย |

### รายงาน (`petty_cash.report:read`) — ผ่าน `GET /reports?book=`

| `book` | parameter | ผลลัพธ์ |
|---|---|---|
| `petty-cash-voucher-register` | `start_date, end_date` (บังคับ), `fund_id, status, page, page_size` | `rows` = แถวใบสำคัญจ่าย + `totals{net,vat,gross}` |
| `petty-cash-fund-balance` | `end_date` (ไม่ส่ง = วันนี้) | ต่อกองทุน: `fund, custodian, imprest_amount, funded, cash_on_hand, pending_replenishment, requested` |
| `petty-cash-input-vat` | `start_date, end_date` (บังคับ), `page, page_size` | ภาษีซื้อจากใบสำคัญจ่ายที่ชดเชยแล้ว (ตามวันที่การเงินจ่าย) — ยอดนี้รวมใน `vat-summary` (ภ.พ.30) ด้วย |

## 4.13 Endpoint — hr (บุคคล: ผู้รับเหมา)

HR บันทึกงานและตั้งค้างจ่ายเท่านั้น — จ่ายเงินที่ **การเงิน** (`POST /payments` kind `contractor`) พร้อมภาษีหัก ณ ที่จ่าย ภ.ง.ด.3 / 53 ของการเงิน

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET / PUT | `/hr-settings` | `hr.settings:read` / `manage` | `journal_id, labor_account_id, payable_account_id, advance_account_id` — ตั้งให้อัตโนมัติตอนสร้างบริษัท (GEN, ค่าแรงตามประเภทธุรกิจ, 2102020100); บริษัทเดิมเติมให้ตอนเริ่มโปรแกรม |
| GET / POST | `/hr-contractors` | `hr.contractor:read` / `manage` | `?q=&status=&tax_type=&sort=code\|name\|updated_at`; body `code, name, tax_type (individual\|juristic), tax_id (13 หลัก ไม่บังคับ), branch_no, address, phone, bank{bank_name,account_no,account_name}, wht_rate (ไม่ส่ง = 3), note, status` — รหัส / เลขผู้เสียภาษีซ้ำ = 409 |
| GET / PUT | `/hr-contractors/{contractorID}` | เหมือนบน | ไม่มีลบ (ปิดใช้งานแทน) |
| GET / POST | `/hr-contractors/{contractorID}/rates` | `read` / `manage` | body `project_site_id (ไม่ส่ง = ทุกโครงการ), effective_from, daily_rate (> 0), ot_hourly_rate, note`; ตอบอัตราทั้งหมดของผู้รับเหมา; ซ้ำโครงการ + วันที่ = 409 |
| PUT / DELETE | `/hr-contractors/{contractorID}/rates/{rateID}` | `manage` | ใบที่อนุมัติแล้วแช่ยอดไว้ — ไม่กระทบ |
| GET | `/hr-day-sheets?date=` | `hr.timesheet:read` | ทุกคนที่ใช้งานอยู่ (+ คนที่ปิดแล้วแต่มีรายการ) พร้อม `entry{kind, project, days, ot_hours, note}` ของวันนั้น + `locked` |
| PUT | `/hr-day-sheets` | `hr.timesheet:manage` | body `date, entries[{contractor_id, kind (work\|leave\|absent), project_site_id (work), days (1\|0.5), ot_hours, note}]` — แทนที่ทั้งวัน; คนเดียวกันซ้ำ = 409; รอบอนุมัติแล้ว / โครงการไม่ active / นอกช่วงโครงการ = 422 |
| GET | `/hr-calendar?from=&to=&project_site_id=&contractor_id=` | `hr.timesheet:read` | ช่วง ≤ 31 วัน — `rows[{contractor, days[{date, kind, project, days, ot_hours}]}]` + `locked` |
| GET / POST | `/hr-advances` | `hr.advance:read` / `manage` | `?q=&contractor_id=&status=&outstanding=true&from=&to=`; body `contractor_id, fund_id (กองทุนเงินสดย่อย), date, amount, note` → ออกใบสำคัญจ่ายเงินสดย่อย (อนุมัติแล้ว) ทันที |
| GET | `/hr-advances/{advanceID}` | `read` | `deducted, outstanding, voucher, deductions[{pay_run, amount}]` |
| POST | `/hr-advances/{advanceID}/cancel` | `manage` | ยังไม่ถูกหัก (422) — ยกเลิกใบสำคัญจ่ายเงินสดย่อยด้วย |
| GET / POST | `/hr-jobs` | `hr.timesheet:read` / `manage` | งานเหมา `?q=&contractor_id=&project_site_id=&from=&to=`; body `contractor_id, project_site_id, date, description, quantity, unit, unit_price` → `amount` |
| GET / PUT / DELETE | `/hr-jobs/{jobID}` | เหมือนบน | `locked` = รอบของวันที่อนุมัติแล้ว (แก้ / ลบ = 422) |
| GET / POST | `/hr-adjustment-types` | `hr.pay_run:read` / `hr.settings:manage` | `code, name, kind (addition\|deduction), account_id, status`; ลบที่ถูกใช้แล้ว = 409 |
| GET / PUT / DELETE | `/hr-adjustment-types/{typeID}` | เหมือนบน | |
| GET / POST | `/hr-pay-runs` | `hr.pay_run:read` / `manage` | `?q=&status=&from=&to=&sort=period\|document_no`; body `period_start` (วันที่ 1 หรือ 16), `description`; รอบซ้ำ = 409; เลขที่ `WG` |
| GET / PUT | `/hr-pay-runs/{payRunID}` | `read` / `manage` | ร่าง: `slips` คำนวณสด (`missing_rates` = วันที่ไม่มีอัตรา, `advance` / `advances` = เงินเบิกที่หักอัตโนมัติ); PUT (ร่าง) body `description, adjustments[{contractor_id, type_id, amount, note}]` แทนที่ทั้งชุด |
| POST | `/hr-pay-runs/{payRunID}/approve` | `hr.pay_run:approve` | แช่ใบรายคน + ลงบัญชี ณ วันสิ้นรอบ: Dr ค่าแรง (มิติโครงการ) + Dr เงินบวก / Cr เงินหัก / Cr ค่าแรงค้างจ่าย |
| POST | `/hr-pay-runs/{payRunID}/cancel` | `manage` (ร่าง) / `approve` (อนุมัติแล้ว) | อนุมัติแล้วที่มีการจ่าย = 422; กลับรายการบัญชี |
| GET | `/payments/open-pay-slips?contractor_id=` | `finance.payment:read` | (finance) ใบรายคนค้างจ่าย + `wht_rate` ที่แนะนำ |
| GET | `/payments/open-payrolls` | `finance.payment:read` | (finance) งวดเงินเดือนที่อนุมัติแล้วรอจ่าย (`net` = ยอดทั้งงวด, `partner_ref` = คำอธิบาย) |
| POST | `/payments` kind `payroll` | `finance.payment:post` | body `date, lines[{invoice_id = id งวดเงินเดือน, amount = สุทธิทั้งงวด}], methods[]` — 1 บรรทัด, ยอดเต็มงวด, ไม่มีภาษีหัก ณ ที่จ่าย, วันที่ไม่ก่อนสิ้นงวด; Dr เงินเดือนค้างจ่าย / Cr ธนาคาร; ยกเลิกใบจ่าย = งวดกลับเป็นรอจ่าย |
| POST | `/payments` kind `contractor` | `finance.payment:post` | body `contractor_id, date, lines[{invoice_id = id ใบรายคน, amount, wht_type_id}], methods[]` — วันที่ไม่ก่อนสิ้นรอบ, ไม่เกินค้าง; Dr ค่าแรงค้างจ่าย / Cr ธนาคาร + Cr ภาษีหัก ณ ที่จ่าย; ยกเลิกใบจ่าย = คืนยอดค้าง |

### รายงาน (`hr.report:read`) — ผ่าน `GET /reports?book=`

| `book` | parameter | ผลลัพธ์ |
|---|---|---|
| `hr-attendance` | `start_date, end_date` (บังคับ), `project_site_id, contractor_id` | วันทำงาน / OT จากลงงาน (รวมรอบที่ยังไม่อนุมัติ) รายคน × โครงการ |
| `hr-project-labor` | เหมือนบน | ค่าแรงตามโครงการจากใบที่อนุมัติ (วัน / OT / ค่าแรง / ค่า OT / งานเหมา / รวม) + `totals` |
| `hr-contractor-summary` | เหมือนบน | สรุปรายคน: ค่าแรงรวม / บวก / หัก / สุทธิ / ภาษีประมาณการ / จ่ายแล้ว / ค้าง + `totals` |
| `hr-outstanding` | `start_date, end_date` (ไม่บังคับ = ทุกรอบ), `project_site_id, contractor_id` | ใบรายคนที่ยังค้างจ่าย |
| `hr-payroll-register` | `start_date, end_date` (บังคับ) | ใบรายคนของงวดเงินเดือนที่อนุมัติ (วันสิ้นงวดในช่วง) + `totals` |
| `hr-pnd1` | `month=YYYY-MM` | ภ.ง.ด.1: เงินได้ / ภาษี / ประกันสังคม / กองทุนต่อพนักงาน + ยอดรวม |
| `hr-pnd1a` | `year`, `employee_id` (ไม่บังคับ) | ภ.ง.ด.1ก / 50 ทวิ ทั้งปี |
| `hr-sso` | `month=YYYY-MM` | สปส.1-10: ค่าจ้าง (หลังขั้นต่ำ / เพดาน) / สมทบลูกจ้าง / นายจ้าง + เลขที่บัญชีนายจ้าง / สาขา |
| `hr-leave-balances` | `year`, `employee_id` (ไม่บังคับ) | สิทธิ์ / ใช้แล้ว / คงเหลือ ต่อพนักงาน × ประเภทลา |

### เงินเดือนพนักงานประจำ (แอป "เงินเดือน")

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET / PUT | `/hr-payroll-settings` | `hr.settings:read` / `manage` | บัญชี 9 ตัว (`*_account_id`), `sso_rate, sso_floor, sso_ceiling, sso_account_no, sso_branch_no, work_start (HH:MM), late_deduction` |
| GET / POST | `/hr-employees` | `hr.employee:read` / `manage` | `?q=&status=&schedule=&department_id=&sort=code\|name\|start_date`; body `code, title, first_name, last_name, national_id (13), address, phone, department_id, position, start_date, end_date, schedule (monthly\|semimonthly), sso_enrolled, pf_rate, pf_employer, bank{}, status`; ตอบ `salary` ปัจจุบัน |
| GET / PUT | `/hr-employees/{employeeID}` | เหมือนบน | รหัส / เลขบัตรซ้ำ = 409 |
| GET / POST | `/hr-employees/{employeeID}/salaries` | `read` / `manage` | body `effective_from, amount, note`; ตอบประวัติทั้งหมด |
| PUT / DELETE | `/hr-employees/{employeeID}/salaries/{salaryID}` | `manage` | |
| GET / PUT | `/hr-employees/{employeeID}/allowances/{year}` | `read` / `manage` | `spouse, children, parents, life_insurance, health_insurance, home_loan_interest, other, opening{month (0–11), income, tax, sso, pf}` — ยอดยกมาก่อนเริ่มใช้ระบบ (ม.ค. ถึง `month`) |
| GET | `/hr-time-sheets?date=` | `hr.attendance:read` | `work_start, locked, rows[{employee, status, entry{check_in, check_out, late_minutes, ot_hours, ot_multiplier, note}, leave}]` |
| PUT | `/hr-time-sheets` | `hr.attendance:manage` | body `date, entries[{employee_id, check_in, check_out, ot_hours, ot_multiplier (1\|1.5\|2\|3), note}]` — แทนที่ทั้งวัน; งวดอนุมัติแล้ว = 422 |
| GET / POST | `/hr-leaves` | `hr.attendance:read` / `manage` | `?q=&employee_id=&type_id=&status=&from=&to=`; body `employee_id, type_id, from, to, days (ไม่ส่ง = จำนวนวันในช่วง), note`; ซ้อน = 409 |
| GET / PUT | `/hr-leaves/{leaveID}` + POST `/cancel` | เหมือนบน | `locked` = งวดที่ครอบช่วงลาอนุมัติแล้ว |
| GET / POST / PUT / DELETE | `/hr-leave-types[/{typeID}]` | `hr.attendance:read` / `hr.settings:manage` | `code, name, paid, quota, status`; ลบที่ถูกใช้ = 409 |
| GET / POST / PUT / DELETE | `/hr-income-types[/{typeID}]` | `hr.payroll:read` / `hr.settings:manage` | `code, name, kind (earning\|deduction), taxable, sso, irregular, account_id, status`; ลบที่ถูกใช้ = 409 |
| GET / POST | `/hr-loans` | `hr.payroll:read` / `manage` | `?q=&employee_id=&status=&outstanding=true`; body `employee_id, fund_id, date, amount, installment, note` → ใบสำคัญจ่ายเงินสดย่อย; เลขที่ `LN` |
| GET | `/hr-loans/{loanID}` + POST `/cancel` | `read` / `manage` | ถูกหักแล้ว = 422 |
| GET / POST | `/hr-payrolls` | `hr.payroll:read` / `manage` | `?q=&schedule=&status=&sort=period\|document_no\|created_at`; body `schedule, period_start (1 / 16), description`; งวดซ้ำ = 409; เลขที่ `PY` |
| GET / PUT | `/hr-payrolls/{payrollID}` | `read` / `manage` | ร่าง: `slips` คำนวณสด (`missing` = ไม่มีเงินเดือน); PUT body `description, lines[{employee_id, type_id, amount, note}]` |
| POST | `/hr-payrolls/{payrollID}/approve` | `hr.payroll:approve` | แช่ยอด + ลงบัญชี ณ วันสิ้นงวด (มิติแผนก) |
| POST | `/hr-payrolls/{payrollID}/cancel` | `manage` (ร่าง) / `approve` (อนุมัติแล้ว) | จ่ายแล้ว = 422; กลับรายการ + คืนยอดเงินกู้ |
| GET | `/hr-payroll-exports/pnd1?month=` | `hr.report:read` | ไฟล์ข้อความ ภ.ง.ด.1: `ลำดับ\|เลขบัตร\|คำนำหน้า\|ชื่อ\|นามสกุล\|ที่อยู่\|วันที่จ่าย (พ.ศ.)\|1\|เงินได้\|ภาษี\|1` CRLF |
| GET | `/hr-payroll-exports/sso?month=&paid_date=` | `hr.report:read` | สปส.1-10 ความยาวคงที่ TIS-620 (record 1 หัว / 2 ผู้ประกันตน) |

## 4.14 Endpoint — assets (ทรัพย์สินถาวร)

ราคาทุนลงบัญชีไว้แล้วตอนซื้อ — ทะเบียนอ้างบรรทัดรายการบัญชีนั้น; module นี้ลงบัญชีเฉพาะค่าเสื่อมและการจำหน่าย

| Method | Path | สิทธิ์ | หมายเหตุ |
|---|---|---|---|
| GET / PUT | `/fixed-asset-settings` | `assets.asset:read` / `assets.settings:manage` | `journal_id, disposal_account_id` |
| GET / POST | `/fixed-asset-categories` | `assets.asset:read` / `assets.settings:manage` | `?q=&status=&sort=code\|name\|updated_at`; body `code, name, cost_account_id, depreciable, accumulated_account_id, expense_account_id, useful_life_months, status` |
| GET / PUT | `/fixed-asset-categories/{categoryID}` | เหมือนบน | response มี `asset_count` |
| GET | `/fixed-asset-sources?category_id=&from=&to=` | `assets.asset:manage` | บรรทัดเดบิตบัญชีราคาทุนของหมวดที่ยังขึ้นทะเบียนไม่ครบ: `entry_id, entry_no, line_no, date, reference, description, amount, registered, remaining, department, document` — `document` = เอกสารซื้อ `{type (goods_receipt\|supplier_invoice\|service_invoice), id, document_no, supplier, items[{item, description, quantity, amount}]}` (items เฉพาะบรรทัดที่ลงบัญชีราคาทุนเดียวกัน) หรือ null |
| GET / POST | `/fixed-assets` | `assets.asset:read` / `manage` | `?q=&category_id=&department_id=&status=&sort=asset_no\|name\|acquired_on\|cost`; body `source (ledger\|opening), entry_id, line_no` (ledger) / `opening_as_of, opening_accumulated` (opening), `name, category_id, acquired_on, in_service_on (ไม่ส่ง = วันที่ได้มา), cost, salvage_value, useful_life_months, department_id, location, note` — ledger: ไม่ส่งราคาทุน / วันที่ / แผนก = ใช้ของบรรทัด |
| GET / PUT | `/fixed-assets/{assetID}` | เหมือนบน | response มี `accumulated_depreciation, book_value, monthly_depreciation, fully_depreciated_on, has_depreciation, source, disposal, depreciation[], transfers[]`; แผนก / สถานที่เปลี่ยนผ่าน transfer; มีค่าเสื่อมแล้วแก้ข้อมูลที่มีผลต่อค่าเสื่อม = 422 |
| POST | `/fixed-assets/{assetID}/cancel` | `manage` | เฉพาะที่ยังไม่มีค่าเสื่อม |
| POST | `/fixed-assets/{assetID}/transfer` | `manage` | body `date, department_id, location, note` — ไม่เปลี่ยน = 422 |
| POST | `/fixed-assets/{assetID}/dispose` | `assets.asset:dispose` | body `kind (sale\|write_off), date, reference, note` → ลงบัญชีค่าเสื่อมถึงวันจำหน่าย + ตัดราคาทุน / ค่าเสื่อมสะสม (ดู FA-09) |
| POST | `/fixed-assets/{assetID}/cancel-disposal` | `dispose` | กลับรายการบัญชีการจำหน่าย |
| GET | `/depreciation-runs` | `assets.asset:read` | `?year=&status=&sort=period\|created_at` |
| GET | `/depreciation-runs/preview?year=&month=` | `assets.asset:read` | ตัวอย่างยอดต่อทรัพย์สิน (ไม่บันทึก) |
| POST | `/depreciation-runs` | `assets.depreciation:post` | body `year, month` — เดือนที่มีแล้ว = 409; ก่อนเดือนล่าสุด / ไม่มียอด = 422 |
| GET | `/depreciation-runs/{runID}` | `read` | มี `lines[{asset, category, amount, department}]` |
| POST | `/depreciation-runs/{runID}/cancel` | `post` | เฉพาะเดือนล่าสุด; มีทรัพย์สินที่จำหน่ายภายหลัง = 422 |

### รายงาน (`assets.report:read`) — ผ่าน `GET /reports?book=`

| `book` | parameter | ผลลัพธ์ |
|---|---|---|
| `fixed-asset-register` | `end_date` (ไม่ส่ง = วันนี้), `category_id, q, page, page_size` | `rows` = ทรัพย์สินที่มีอยู่ ณ วันที่ + `cost, accumulated_depreciation, book_value` และ `totals` ของทุกแถว |

## 4.15 Endpoint — audit (ประวัติการใช้งาน)

`GET /companies/{companyID}/audit-events?module=&entity_type=&entity_id=&user_id=&action=&from=&to=&q=&page=&page_size=` — `audit.log:read`

- เหตุการณ์ = การเปลี่ยนแปลงของรายการหนึ่งในทรานแซกชันเดียว ล่าสุดก่อน; `from` / `to` เป็นวันตามเวลาไทย; `q` ค้นหาป้าย (เลขที่ / รหัส); `action` ตรงกับชนิดของเหตุการณ์
- `data[]`: `at`, `user` (`{id, name}`; null = ระบบ; name ว่าง = ไม่ได้เป็นสมาชิกแล้ว), `module`, `entity_type` (ชื่อตาราง), `entity_id`, `label`, `action`, `changes[]` (`{field, before, after}` — ค่าเป็น JSON ตามที่เก็บ), `lines[]` (`{table, key, action, changes[]}` — บรรทัดของเอกสาร)
- 3 คิวรี: หัวเหตุการณ์ (GROUP BY + แบ่งหน้า + `COUNT(*) OVER ()`), แถวของเหตุการณ์ในหน้า, ชื่อผู้ใช้ — แยกเพราะแบ่งหน้าตามเหตุการณ์ ไม่ใช่ตามแถว
- 400 ตัวกรองผิดรูปแบบ, 403 ไม่มีสิทธิ์

## Dashboard (ภาพรวมของแต่ละแอป)

`GET /companies/{companyID}/dashboards/{app}?start_date=&end_date=` — ต้องส่งทั้งสองวัน (ผิด = 400 `invalid_query_parameter`), อ่านอย่างเดียวไม่ใช้ transaction, แต่ละ module ใช้ aggregate query ไม่เกิน ~5 ครั้ง

| app | สิทธิ์ | เนื้อหา |
|---|---|---|
| `sales` | `sales.report:read` | ยอดขายก่อน VAT ช่วงนี้ / ช่วงก่อน, จำนวนใบกำกับภาษี, รายเดือนตามปีบัญชีที่ครอบคลุม end_date (`fiscal_year {year, start_date, end_date}`) + `previous_year` ปีบัญชีก่อนหน้าเดือนต่อเดือน (null เมื่อไม่มียอด; ไม่มีปีบัญชี = 12 เดือนล่าสุด และ `fiscal_year` = null), ใบเสนอราคารอตอบรับ, ใบสั่งขายร่าง / ค้างส่ง / ค้างออกบิล, ลูกหนี้ค้างรับ + เกินกำหนด + อายุหนี้ ณ end_date, ลูกค้า top 5 |
| `purchasing` | `purchasing.report:read` | ยอดซื้อ (ตาม posting_date), 12 เดือน, ใบสั่งซื้อร่าง / ค้างรับ / ค้างรับใบแจ้งหนี้, เจ้าหนี้ค้างจ่าย + เกินกำหนด + ครบกำหนดใน 7 วัน + อายุหนี้, ผู้ขาย top 5 |
| `inventory` | `inventory.report:read` | มูลค่าคงเหลือ ณ end_date (รวม / ตามคลัง), จำนวนสินค้านับสต็อก, ต่ำกว่าจุดสั่งซื้อ (10 อันดับ + จำนวนทั้งหมด), เอกสารรับ / เบิกในช่วง, มูลค่ารับเข้า / จ่ายออกรายเดือน (ไม่รวมโอนคลัง) |
| `finance` | `finance.report:read` | ยอดบัญชีเงินสด / ธนาคารตามบัญชีแยกประเภท ณ end_date (รวมยอดยกมาจากสมุดรายวัน), เงินรับ / จ่ายจริง, กระแสสุทธิ, จำนวนโอน, 12 เดือน (ไม่รวมโอน), ภาษีหัก ณ ที่จ่าย (หักไว้ / ถูกหัก), รายการล่าสุด 6 รายการ |
| `accounting` | `ledger.report:read` | รายได้ / ค่าใช้จ่าย / กำไรสุทธิช่วงนี้และช่วงก่อน (ไม่รวมบัญชีพัก), 12 เดือน, ยอดบัญชีพัก ณ end_date, จำนวนรายการบัญชี, รายการล่าสุด 5 รายการ, งวดบัญชีที่ครอบคลุม end_date |

- "ช่วงก่อน" = จำนวนวันเท่ากันก่อน start_date; รายเดือน = 12 เดือนถึงเดือนของ end_date (เติม 0 ครบ 12 เดือน เรียงเก่า → ใหม่); จำนวนเงินเป็น string
