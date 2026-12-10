# 3. Database

- PostgreSQL (ทดสอบกับ 16) — ทุกเวลาเก็บเป็น UTC, primary key เป็น UUID ที่สร้างฝั่งแอป
- ชื่อตารางขึ้นต้นด้วยชื่อ module (`identity_*`, `organization_*`)
- schema สร้าง / เปลี่ยนด้วย versioned migration ตอนเริ่มโปรแกรม (ตาราง `schema_migrations`; baseline ใช้ GORM `AutoMigrate` ของทุก module — ดู [06-deployment.md §6.4](06-deployment.md))

## 3.1 ER Diagram

```text
identity (เก็บ company_id แต่ไม่มี FK ข้าม module ไป organization_companies)
────────
identity_users ─┐
                │1     n┌──────────────────────┐
                └──────►│ identity_memberships │  company_id
                        └──────────┬───────────┘
                                   │1
                                   │n
                     ┌─────────────▼─────────────┐  n   1┌─────────────────┐
                     │ identity_membership_roles │──────►│ identity_roles  │  company_id
                     └───────────────────────────┘       └────────┬────────┘
                                                                  │1..n
                                                     identity_role_permissions

organization (─< = หนึ่งต่อหลาย ผ่าน company_id + FK)
────────────
organization_companies                      ← tenant ของทั้งระบบ
 ├─< organization_branches
 ├─< organization_business_units            parent_id → business_units (self)
 ├─< organization_departments               parent_id → departments (self), business_unit_id → business_units, branch_id → branches
 ├─< organization_cost_centers              department_id → departments
 ├─< organization_project_sites             branch_id → branches, cost_center_id → cost_centers
 └─< organization_fiscal_years
        └─< organization_fiscal_periods
```

## 3.2 ตาราง — identity

| ตาราง | คอลัมน์หลัก | Constraint |
|---|---|---|
| `identity_users` | id, email, name, password_hash, status | UNIQUE `email` |
| `identity_roles` | id, company_id, code, name, description, is_system | UNIQUE `(company_id, code)` |
| `identity_role_permissions` | role_id, permission | PK `(role_id, permission)`, FK role CASCADE |
| `identity_memberships` | id, company_id, user_id, status, password_reset_at (ผู้ดูแลรีเซ็ตรหัสผ่านล่าสุด — audit log ของบริษัทเห็นว่าใครรีเซ็ต) | UNIQUE `(company_id, user_id)`, index `user_id`, FK user RESTRICT |
| `identity_membership_roles` | membership_id, role_id | PK คู่, FK membership CASCADE, FK role **RESTRICT** (ลบ role ที่มีคนใช้ไม่ได้) |

`company_id` ใน identity ไม่มี FK — บริษัทกับ owner ถูกสร้างใน transaction เดียวกันเสมอ จึงไม่มี membership ที่ไม่มีบริษัท

## 3.3 ตาราง — organization

| ตาราง | คอลัมน์หลัก | Constraint / Index |
|---|---|---|
| `organization_companies` | id, code, name, tax_id, legal_name_th/en, address_*, phone, email, website, base_currency, fiscal_year_start_month, amount_decimals, quantity_decimals, status | UNIQUE `code` (ทั้งระบบ); CHECK month 1–12, CHECK decimals 0–6, CHECK status; **ไม่มี soft delete** (ปิดด้วย status) |
| `organization_branches` | id, company_id, code, name, tax_branch_no, address_*, phone, status, deleted_at | partial UNIQUE `(company_id, code)` และ `(company_id, tax_branch_no)` `WHERE deleted_at IS NULL`; CHECK status |
| `organization_business_units` | id, company_id, code, name, parent_id, status, deleted_at | partial UNIQUE code; FK parent (self) RESTRICT; CHECK status |
| `organization_departments` | id, company_id, code, name, parent_id, business_unit_id, branch_id, status, deleted_at | partial UNIQUE code; FK parent / BU / branch RESTRICT; CHECK status |
| `organization_cost_centers` | id, company_id, code, name, department_id, valid_from, valid_to, status, deleted_at | partial UNIQUE code; FK department; CHECK `valid_to IS NULL OR valid_to >= valid_from` |
| `organization_project_sites` | id, company_id, code, name, branch_id, cost_center_id, address_*, start_date, end_date, status, deleted_at | partial UNIQUE code; FK branch / cost center; CHECK วันที่, CHECK status `planned/active/closed` |
| `organization_fiscal_years` | id, company_id, year, start_date, end_date | UNIQUE `(company_id, year)`; CHECK `end_date > start_date`; **ไม่มี soft delete** |
| `organization_fiscal_periods` | id, fiscal_year_id, period_no, start_date, end_date, status | UNIQUE `(fiscal_year_id, period_no)`; CHECK period_no 1–12, วันที่, status `open/closed`; index `(start_date, end_date)` |
| `organization_document_numberings` | company_id, doc_type, prefix, template | PK `(company_id, doc_type)` — ไม่มีแถว = ค่าเริ่มต้นของชนิดเอกสาร |

- ทุกตาราง (ยกเว้น `organization_companies`, `organization_fiscal_periods`) มี FK `company_id → organization_companies` (RESTRICT)
- `address_*` = `address_line, address_sub_district, address_district, address_province, address_postal_code, address_country` (ค่าเริ่มต้น `TH`)

## 3.3.1 ตาราง — ledger

```text
ledger_accounts ◄─ parent_id (self)
   ▲ account_id
ledger_journal_lines ─► ledger_journal_entries ─► ledger_journals ◄─ ledger_journal_sequences
   (entry_id, line_no)     reversal_of_id / reversed_by_id → ledger_journal_entries (self)
```

| ตาราง | คอลัมน์หลัก | Constraint / Index |
|---|---|---|
| `ledger_accounts` | id, company_id, code, name, name_en, type, parent_id, postable, status, description, deleted_at | partial UNIQUE `(company_id, code)`; FK parent (self) RESTRICT; CHECK type 5 หมวด + `suspense` (บัญชีพัก), CHECK status — migration ลบ CHECK type เดิมแล้วให้ AutoMigrate สร้างใหม่ |
| `ledger_journals` | id, company_id, code, name, number_template, status, deleted_at | partial UNIQUE `(company_id, code)`; CHECK status |
| `ledger_journal_entries` | id, company_id, journal_id, entry_no, entry_date, fiscal_period_id, description, reference, status, total_debit, total_credit, reversal_of_id, reversed_by_id, posted_at, posted_by, created_by | UNIQUE `(company_id, entry_no) WHERE entry_no IS NOT NULL`; index `(company_id, entry_date)`; FK journal / reversal (self) RESTRICT; CHECK status; **CHECK ไม่ใช่ draft ⇒ มี entry_no / งวด / ผู้ผ่าน**; **CHECK ไม่ใช่ draft ⇒ total_debit = total_credit > 0**; `is_opening` (งบทดลองยกมา) + **partial UNIQUE `(company_id) WHERE is_opening AND status = 'posted'`** (`uq_ledger_entries_opening` — ที่ผ่านแล้วมีได้ 1 รายการ) |
| `ledger_journal_lines` | entry_id, line_no, account_id, description, debit, credit, branch_id, department_id, cost_center_id, project_site_id | PK `(entry_id, line_no)`; FK entry CASCADE, FK account RESTRICT; index account_id; **CHECK debit ≥ 0, credit ≥ 0 และมีด้านเดียวที่ > 0** |
| `ledger_number_sequences` | journal_id, period_key, company_id, last_no | PK `(journal_id, period_key)`; FK journal (แทน `ledger_journal_sequences` — ย้ายข้อมูลเป็นคีย์ `F<ปีบัญชี>` ตอน migrate) |

- จำนวนเงินเป็น `NUMERIC(24,6)` — ทศนิยมที่ยอมรับกำหนดต่อบริษัท (`amount_decimals`)
- `company_id`, `fiscal_period_id` และมิติวิเคราะห์ไม่มี FK ข้าม module — ตรวจผ่าน organization ตอนบันทึก / ผ่านรายการ
- ข้อจำกัดที่รู้: organization ลบ (soft delete) สาขา / แผนก ฯลฯ ที่ถูกใช้ในบรรทัดรายการได้ เพราะไม่รู้จักตารางของ ledger — id ในรายการเดิมยังอยู่ครบ
- **รายงานคำนวณจากบรรทัดรายการทุกครั้ง** (ยังไม่มีตารางยอดสะสม):
  - รายงานแต่ละตัวใช้ `SUM(CASE ...)` ต่อบัญชี 1 query ครอบทุกช่วงวันที่
  - บวกผังบัญชีอีก 1 query

## 3.3.2 ตาราง — inventory

| ตาราง | คอลัมน์หลัก | Constraint / Index |
|---|---|---|
| `inventory_uoms`, `inventory_item_categories` | id, company_id, code, name, status, deleted_at | partial UNIQUE `(company_id, code)`; CHECK status |
| `inventory_warehouses` | + branch_id (organization, ไม่มี FK) | partial UNIQUE code |
| `inventory_items` | id, company_id, code, name, name_en, type, uom_id, category_id, reorder_point, status, deleted_at | partial UNIQUE code; FK uom / category RESTRICT; CHECK type, CHECK reorder ≥ 0 |
| `inventory_documents` | id, company_id, doc_type, document_no, doc_date, warehouse_id, to_warehouse_id, fiscal_period_id, reference, description, status, total_value, posted_at/by, cancelled_at/by, created_by | UNIQUE `(company_id, document_no) WHERE document_no IS NOT NULL`; index `(company_id, doc_date)`; **CHECK ผ่านแล้วต้องมีเลขที่ / งวด / ผู้ผ่าน**; **CHECK transfer ต้องมีคลังปลายทางที่ต่างกัน**; CHECK `doc_type` (`chk_inv_documents_type2` — เพิ่ม `opening` = สินค้ายกมา; migrate ลบ `chk_inv_documents_type` เดิม); CHECK ยกเลิกต้องมีผู้ยกเลิก |
| `inventory_document_lines` | document_id, line_no, item_id, quantity, unit_cost, value, description | PK `(document_id, line_no)`; FK CASCADE / item RESTRICT; CHECK quantity ≠ 0, unit_cost ≥ 0, value ≥ 0 |
| `inventory_layers` | id, company_id, item_id, warehouse_id, layer_date, document_id, line_no, quantity, value, remaining_quantity, remaining_value | **partial index `(company_id, item_id, warehouse_id, layer_date, id) WHERE remaining_quantity > 0`**; **CHECK 0 ≤ remaining ≤ quantity** |
| `inventory_movements` | id, company_id, item_id, warehouse_id, movement_date, document_id, line_no, quantity (±), value (±) | index `(company_id, item_id, warehouse_id, movement_date)`; CHECK quantity ≠ 0 |
| `inventory_allocations` | movement_id, layer_id, quantity, value | PK คู่; FK RESTRICT ทั้งสองฝั่ง |
| `inventory_number_sequences` | company_id, doc_type, period_key, last_no | PK `(company_id, doc_type, period_key)` (แทน `inventory_sequences`) |
| `inventory_settings` | company_id, default_purchase_account_id, default_inventory_account_id, cogs_account_id, journal_id | PK company_id — แถวนี้ใช้ lock การเปลี่ยนระบบบัญชี (FOR UPDATE) เทียบกับการลงบัญชีซื้อ (FOR SHARE) |
| `inventory_accounting_systems` | company_id, from_year, system | PK `(company_id, from_year)`; CHECK system IN (perpetual, periodic) |
| `inventory_counts` | id, company_id, count_no, count_date, warehouse_id, description, status, adjustment_id, created_by, confirmed_at/by, cancelled_at/by | UNIQUE `(company_id, count_no) WHERE count_no IS NOT NULL`; **CHECK ไม่ใช่ draft ต้องมีเลขที่ + ผู้ยืนยัน**; CHECK ยกเลิกต้องมีผู้ยกเลิก; CHECK status; FK adjustment → `inventory_documents` RESTRICT; index `(company_id, count_date)` |
| `inventory_count_lines` | count_id, item_id, system_quantity, counted_quantity (null = ยังไม่นับ), unit_cost, note | PK `(count_id, item_id)`; FK CASCADE / item RESTRICT; CHECK counted ≥ 0, unit_cost ≥ 0 |
| `inventory_period_closings` | id, company_id, fiscal_period_id, fiscal_year, period_end, entry_id, entry_no, adjustment, status, created_by, cancelled_at/by | **partial UNIQUE `(company_id, fiscal_period_id) WHERE status = 'posted'`** (งวดละครั้ง); index `(company_id, period_end)` |

เพิ่มในตารางเดิม: `inventory_items` / `inventory_item_categories` มี `purchase_account_id`, `inventory_account_id`, `revenue_account_id` (บัญชีของ ledger, ไม่มี FK); `inventory_documents` มี `fiscal_year` (ใช้ตรวจการเปลี่ยนระบบบัญชี — เอกสารเก่าเติมจากเลขที่ตอน migrate)

- จำนวน / มูลค่าทั้งหมดเป็น `NUMERIC(24,6)`
- ยอดคงเหลือ = ผลรวมของ `inventory_movements` (เท่ากับ remaining ของชั้นทั้งหมด) — ไม่มีตารางยอดสะสมแยก
- ยกเลิกเอกสาร: ชั้นที่เอกสารสร้างถูกปิด (remaining = 0, ไม่ลบ — ประวัติ allocation อ้างถึง), ชั้นที่ถูกตัดได้คืน, เพิ่มการเคลื่อนไหวกลับรายการ

## 3.3.3 ตาราง — purchasing

| ตาราง | คอลัมน์หลัก | Constraint / Index |
|---|---|---|
| `purchasing_settings` | company_id, vat_rate, journal_id, grir_account_id, ap_account_id, input_vat_account_id, price_variance_account_id | PK company_id; CHECK vat_rate 0–100 |
| `purchasing_suppliers` | id, company_id, code, name, tax_id, branch_no, address, payment_term_days, vat_registered, tax_type, status, deleted_at | partial UNIQUE code; CHECK term 0–365; CHECK tax_type IN (individual, juristic) |
| `purchasing_orders` | id, company_id, order_no, fiscal_year, supplier_id, order_date, delivery_date, **vat_registered, vat_rate, price_includes_vat, payment_term_days** (เงื่อนไขที่เก็บตอนสร้าง), total_net/vat/gross, status, approved/closed/cancelled by/at | UNIQUE `(company_id, order_no) WHERE order_no IS NOT NULL`; FK supplier RESTRICT; **CHECK ผู้ขายไม่จด VAT ⇒ อัตรา 0 และราคาไม่รวม VAT**; CHECK อนุมัติแล้วต้องมีเลขที่ |
| `purchasing_order_lines` | order_id, line_no, item_id, quantity, unit_price, net, vat, gross, received_qty, invoiced_qty, received_value, cleared_value | **CHECK 0 ≤ received ≤ quantity, 0 ≤ invoiced ≤ received** |
| `purchasing_receipts` (+ `_lines`) | id, document_no, fiscal_year, fiscal_period_id, order_id, supplier_id, receipt_date, warehouse_id, system, stock_document_id/no, total_value, entry_id/no, status; บรรทัด: order_line_no, item_id, stock, quantity, unit_cost, value, account_id | UNIQUE `(company_id, document_no)`; FK order / supplier RESTRICT |
| `purchasing_invoices` (+ `_lines`) | id, document_no, supplier_invoice_no, invoice_date, posting_date, due_date, vat_rate, price_includes_vat, total_net/vat/gross, **paid_amount**, entry_id/no, status; บรรทัด: quantity, unit_price, net, vat, gross, cleared, variance_account_id | UNIQUE `(company_id, document_no)`; **partial UNIQUE `(company_id, supplier_id, supplier_invoice_no) WHERE status = 'posted'`**; CHECK gross = net + vat; **CHECK 0 ≤ paid_amount ≤ total_gross** |
| เจ้าหนี้ยกมา (`purchasing_invoices.kind = 'opening'`) | ไม่มีบรรทัด; `order_id` ว่างได้เฉพาะ opening; `total_vat` = ภาษีซื้อยังไม่ถึงกำหนด | CHECK `chk_pur_invoices_kind3` (goods / service / deposit / opening), `chk_pur_invoices_order` (opening หรือมีใบสั่ง), `chk_pur_invoices_due2` (opening ครบกำหนดก่อนวันที่ลงบัญชีได้) — ลบ constraint ชื่อเดิมใน migrate |
| `purchasing_number_sequences` | company_id, doc_type, period_key, last_no | PK `(company_id, doc_type, period_key)` (แทน `purchasing_sequences`) |
| `purchasing_invoice_settlements` | เหมือน `sales_invoice_settlements` (เอกสารจ่ายเงินของ finance) | อายุเจ้าหนี้รวมยอดตาม settled_on |
| `purchasing_supplier_credits` | id, company_id, supplier_id, source (`credit_note` / `payment`), source_id / source_no, credit_date, amount, used, status | CHECK used ≤ amount, source; index (company_id, supplier_id), source_id — เครดิตของผู้ขาย (อายุเจ้าหนี้แสดงติดลบ) |
| `purchasing_credit_uses` | id, company_id, document_id / document_no (เอกสารการเงินที่ใช้), used_on, credit_id, amount, status | FK credit RESTRICT; index (company_id, document_id), credit_id |

## 3.3.4 ตาราง — finance (การเงิน)

| ตาราง | คอลัมน์หลัก | Constraint / Index |
|---|---|---|
| `finance_cash_accounts` | id, company_id, code, name, type, bank_name, bank_branch, account_no, gl_account_id, status, deleted_at | partial UNIQUE code; CHECK type IN (cash, bank); CHECK bank ต้องมี bank_name + account_no (เปลี่ยนชื่อจาก `cashbank_accounts` คงข้อมูล) |
| `finance_settings` | company_id, receipt / payment / transfer_journal_id, wht_received / wht_pnd3 / wht_pnd53_account_id | PK company_id |
| `finance_wht_types` | id, company_id, code, name, rate, status, deleted_at | partial UNIQUE code; CHECK 0 < rate ≤ 100 |
| `finance_receipts` | id, company_id, document_no, doc_date, kind (customer / supplier_refund / other), party_* (คู่ค้า ณ วันเอกสาร), total_amount, total_wht, total_received, excess (รับเกินยอด), status, fiscal_period_id, entry_id/no, created_by, cancelled_* | UNIQUE (company_id, document_no); index (company_id, doc_date), party_id; CHECK kind, amount ≥ 0, received = amount - wht |
| `finance_receipt_lines` / `_methods` | invoice_id + invoice_no (ใบแจ้งหนี้ขาย หรือเครดิตเมื่อ `credit` = true) **หรือ** account_id, amount, wht / cash_account_id, gl_account_id, amount, reference | CHECK invoice_id กับ account_id มีอย่างใดอย่างหนึ่ง; FK ทะเบียนเงิน RESTRICT |
| `finance_payments` (+ `_lines`, `_methods`) | เหมือนใบรับ (kind เพิ่ม customer_refund, excess = จ่ายเกินยอด) + party_tax_type; บรรทัดมี wht_type_id, wht_rate, wht_base, wht (ณ วันจ่าย), supplier_invoice_no | CHECK paid = amount - wht; FK ประเภทภาษี RESTRICT |
| `finance_transfers` | id, document_no, doc_date, from / to_account_id, from / to_gl_account_id, amount, reference, status, entry_id/no | CHECK from <> to, amount > 0 |
| `finance_number_sequences` | company_id, doc_type, period_key, last_no | PK `(company_id, doc_type, period_key)` |
| `finance_bank_statement_imports` | id, company_id, cash_account_id, file_name, lines, skipped, created_by/at | ลบไฟล์ = ลบบรรทัด (FK CASCADE) |
| `finance_bank_statement_lines` | id, company_id, cash_account_id, import_id (null = กรอกเอง), date, description, reference, amount (+ เข้า / − ออก), balance, row_no | CHECK amount <> 0; index (company_id, cash_account_id, date) |
| `finance_bank_import_formats` | company_id + cash_account_id (PK), encoding, delimiter, skip_rows, คอลัมน์ต่าง ๆ, amount_mode | CHECK amount_mode IN (split, signed) |
| `finance_bank_matches` (+ `_match_statement_lines`, `_match_book_lines`) | id, cash_account_id, date (วันที่ล่าสุดของบรรทัด), auto / statement_line_id / entry_id + line_no + รายละเอียด ณ ตอนจับคู่ | PK statement_line_id และ PK (company_id, entry_id, line_no) = บรรทัดหนึ่งจับคู่ได้ครั้งเดียว; FK บรรทัดธนาคาร RESTRICT |
| `finance_bank_openings` (+ `_items`) | id, company_id, cash_account_id, date, statement_balance, created/updated_by/at; items: opening_id, seq, date, description, reference, amount | UNIQUE `(company_id, cash_account_id)`, UNIQUE `(opening_id, seq)`; FK บัญชีเงิน RESTRICT, items → opening CASCADE; CHECK amount ≠ 0, seq > 0 — จับคู่ผ่าน `finance_bank_match_opening_items` (รายการละแถว, FK รายการ RESTRICT / match CASCADE); `finance_bank_reconciliation_items.opening_item_id` (nullable) |
| `finance_bank_reconciliations` (+ `_items`) | id, cash_account_id, year, month, status (closed / reopened), statement_balance, book_balance, deposits_in_transit, payments_outstanding, bank_credits, bank_debits, closed_*, reopened_* / รายการค้าง (side, entry_id + line_no หรือ statement_line_id, date, amount) | partial UNIQUE (company, cash_account, year, month) WHERE status = 'closed'; CHECK ยอดธนาคารหลังปรับ = ยอดบัญชีหลังปรับ |

- ตารางเดิม `sales_receipts*`, `purchasing_payments*`, `purchasing_wht_types` และคอลัมน์ภาษีหัก ณ ที่จ่ายของค่าตั้งขาย / จัดซื้อถูกลบตอน migrate (ข้อมูลทดสอบเดิมไม่ย้าย — ตัดสินใจ 2026-11-23)

- สินค้า / คลัง / บัญชี / งวด / เอกสารสต็อก / รายการบัญชี เก็บเป็น id ของ module เจ้าของ (ไม่มี FK ข้าม module)

## 3.3.5 ตาราง — sales

| ตาราง | คอลัมน์หลัก | Constraint / Index |
|---|---|---|
| `sales_settings` | company_id, vat_registered, vat_rate, journal_id, ar / output_vat / revenue / cogs / wht account_id | PK company_id; CHECK vat_rate 0–100 |
| `sales_customers` | id, code, name, tax_id, branch_no, address, payment_term_days, tax_type, credit_limit, price_group_id, status, deleted_at | partial UNIQUE code; CHECK credit_limit ≥ 0 |
| `sales_quotations` (+ `_lines`) | id, quotation_no, doc_date, valid_until, customer_id, เงื่อนไข VAT / เครดิตเทอม, total_net/vat/gross, status, order_id | UNIQUE เลขที่ (เมื่อมี); CHECK valid_until ≥ doc_date; **CHECK ไม่จด VAT ⇒ อัตรา 0 + ราคาไม่รวม VAT** |
| `sales_orders` (+ `_lines`) | id, order_no, quotation_id, doc_date, delivery_date, เงื่อนไข VAT / เครดิตเทอม, totals, status; บรรทัด: delivered_qty, invoiced_qty | UNIQUE เลขที่; **UNIQUE quotation_id (แปลงได้ครั้งเดียว)**; **CHECK 0 ≤ delivered ≤ quantity, 0 ≤ invoiced ≤ delivered** |
| `sales_deliveries` (+ `_lines`) | id, document_no, order_id, customer_id, doc_date, warehouse_id, system, stock_document_id/no, total_cost, entry_id/no, status; บรรทัด: quantity, stock, cost, inventory_account_id | UNIQUE `(company_id, document_no)` |
| `sales_invoices` (+ `_lines`) | id, document_no, order_id, with_delivery, doc_date, due_date, vat_rate, totals, **received_amount**, stock_*, entry_id/no, status; บรรทัด: quantity, unit_price, net/vat/gross, revenue_account_id, cost | UNIQUE เลขที่; CHECK gross = net + vat; **CHECK 0 ≤ received ≤ gross** |
| ลูกหนี้ยกมา (`sales_invoices.kind = 'opening'`) | ไม่มีบรรทัด; `total_vat` = ภาษีขายยังไม่ถึงกำหนด | CHECK `chk_sal_invoices_kind2` (invoice / service_invoice / deposit / opening) — ลบ `chk_sal_invoices_kind` เดิมใน migrate |
| `sales_invoice_settlements` | id, company_id, document_id / document_no (เอกสารรับเงินของ finance), settled_on, invoice_id, amount, status | FK invoice RESTRICT; index (company_id, document_id), invoice_id; CHECK amount > 0 — อายุลูกหนี้รวมยอดตาม settled_on |
| `sales_customer_credits` / `sales_credit_uses` | เหมือนฝั่งจัดซื้อ (customer_id, source `credit_note` / `receipt`) | เครดิตของลูกค้า + การใช้ (หักกลบในใบรับ / จ่ายคืนที่การเงิน) |
| `sales_price_groups` | id, company_id, code, name, status | UNIQUE `(company_id, code)`; ลูกค้า `price_group_id` FK RESTRICT |
| `sales_prices` | id, company_id, item_id, group_id / customer_id, unit_price, price_includes_vat, valid_from, valid_to | FK กลุ่ม / ลูกค้า CASCADE; **CHECK มีผู้ใช้ราคาอย่างเดียว**; CHECK valid_to ≥ valid_from; UNIQUE `uq_sal_prices_start (item_id, COALESCE(group_id, customer_id), valid_from)`; index ค้นราคา; ช่วงซ้อน = ล็อกแถวลูกค้า / กลุ่ม (FOR UPDATE) แล้วตรวจ |
| ส่วนลดท้ายบิล | ใบเสนอราคา / ใบสั่งขาย / ขาย (`sales_invoices`): `discount_kind` (CHECK none / percent / amount), `discount_value`, `discount_amount`; บรรทัด: `discount` (ส่วนที่กระจาย — ยอด net / vat / gross เป็นหลังหักแล้ว) | default none / 0 |
| `sales_number_sequences` | company_id, doc_type, period_key, last_no | PK `(company_id, doc_type, period_key)` |

## 3.3.6 ตาราง — hr (เงินเดือนพนักงานประจำ)

| ตาราง | หลัก | constraint |
|---|---|---|
| `hr_payroll_settings` | ค่าตั้งเงินเดือนต่อบริษัท (PK company_id) | CHECK sso_ceiling >= sso_floor |
| `hr_employees` | พนักงาน | UNIQUE (company, code), (company, national_id); CHECK schedule / status / pf 0–15 / end >= start |
| `hr_employee_salaries` | ประวัติเงินเดือน | UNIQUE (employee, effective_from); CHECK amount > 0; FK RESTRICT |
| `hr_tax_allowances` | ค่าลดหย่อน + ยอดยกมา (`opening_month, opening_income, opening_tax, opening_sso, opening_pf`) ต่อปี (PK employee, year) | CHECK จำนวนบุตร / บิดามารดา, opening_month 0–11 |
| `hr_leave_types`, `hr_leaves` | ประเภทลา / การลา | UNIQUE (company, code); CHECK to >= from, days > 0; FK ประเภท RESTRICT (ลบที่ถูกใช้ = 409) |
| `hr_time_records` | ลงเวลา | UNIQUE (company, employee, work_date); CHECK late >= 0, OT 0–24 |
| `hr_income_types` | ประเภทเงินได้ / เงินหัก | UNIQUE (company, code); FK จากบรรทัดของงวด RESTRICT |
| `hr_employee_loans` | เงินกู้ | UNIQUE (company, document_no); CHECK 0 < installment <= amount |
| `hr_payroll_runs` | งวดเงินเดือน | UNIQUE (company, document_no); partial UNIQUE (company, schedule, period_start) WHERE status <> 'cancelled'; CHECK payment_document_id / payment_date มาด้วยกัน |
| `hr_payroll_lines` | เงินได้ / เงินหักที่กรอกในร่าง | PK (run, line_no) CASCADE |
| `hr_payroll_slips` (+ `_lines`) | ใบรายคนที่แช่ยอดตอนอนุมัติ | UNIQUE (run, employee); CHECK net >= 0 AND net = gross - deductions - sso - pf - tax - loan |
| `hr_loan_deductions` | ยอดหักเงินกู้ต่องวด (PK run, loan) | CHECK amount > 0; ยกเลิกงวด = ลบแถว |

## 3.3.7 ตาราง — assets (ทรัพย์สินถาวร)

| ตาราง | หลัก | constraint |
|---|---|---|
| `fixed_asset_settings` | ค่าตั้งต่อบริษัท (PK company_id): สมุดรายวัน, บัญชีกำไร / ขาดทุนจากการจำหน่าย | แถวนี้ถูก `SELECT … FOR UPDATE` เพื่อเรียงลำดับการลงค่าเสื่อม / จำหน่ายของบริษัท |
| `fixed_asset_categories` | หมวด | UNIQUE (company, code); CHECK depreciable = (มีบัญชีค่าเสื่อมสะสม + ค่าเสื่อมราคา + อายุ > 0), อายุ 0–1200 |
| `fixed_assets` | ทะเบียน — ราคาทุน / ซาก / อายุ / บัญชี (คัดลอกจากหมวดตอนขึ้นทะเบียน) / ที่มา / ค่าเสื่อมสะสม / การจำหน่าย | UNIQUE (company, asset_no); CHECK cost > 0, 0 <= salvage < cost, in_service >= acquired, ที่มา (`ledger` มี entry + line / `opening` มีวันที่ยกมา), opening <= accumulated <= cost − salvage, disposed ⇔ มีข้อมูลการจำหน่าย; index (company, source_entry_id, source_line_no) |
| `fixed_asset_transfers` | ประวัติโอนย้าย | FK ทรัพย์สิน |
| `fixed_asset_depreciation_runs` | ค่าเสื่อมประจำเดือน | UNIQUE (company, document_no); partial UNIQUE (company, year, month) WHERE status = 'posted'; CHECK total > 0 |
| `fixed_asset_depreciation_lines` | ยอดต่อทรัพย์สินของแต่ละเดือน (+ แผนก ณ ตอนลง) | PK (run, asset); CHECK amount > 0 |
| `fixed_asset_number_sequences` | ลำดับเลขที่ FA / DEP | |

ยอดที่ขึ้นทะเบียนจากบรรทัดรายการบัญชีรวมกันไม่เกินยอดของบรรทัด — ตรวจภายใต้ `pg_advisory_xact_lock` ต่อบรรทัด

## 3.3.8 ตาราง — audit (ประวัติการใช้งาน)

| ตาราง | หน้าที่ | หมายเหตุ |
|---|---|---|
| `audit_logs` | 1 แถว = แถวข้อมูลที่ถูกเขียน 1 ครั้ง: `company_id`, `tx_id` (`txid_current()`), `at`, `user_id` (null = ระบบ), `module`, `entity_type` / `entity_id` / `label` (รายการ — ตารางลูกใช้เอกสารแม่), `action` (CHECK create / update / status / delete), `source_table`, `row_key` (เช่น line_no), `changes` jsonb `{คอลัมน์: [เดิม, ใหม่]}` | เขียนโดย trigger `audit_row()` เท่านั้น; index `(company_id, at desc)`, `(company_id, entity_type, entity_id)`, `(company_id, user_id, at desc)` |

trigger `audit_row` ติดตั้งบนตารางที่ module ประกาศ (ดู 02-architecture 2.7.1) — `TG_ARGV` = module, คอลัมน์ id, คอลัมน์บริษัท, คอลัมน์ป้าย, ตารางแม่, FK ไปแม่, ป้ายของแม่, คอลัมน์คีย์ของแถว; ตารางลูกหาบริษัท / ป้ายจากแม่ (1 SELECT ด้วย PK)

## 3.4 ข้อตกลงด้านข้อมูล

| เรื่อง | ข้อตกลง |
|---|---|
| Soft delete | master data ของ organization ใช้ `deleted_at`; unique index เป็นแบบ partial จึงนำรหัสกลับมาใช้ได้หลังลบ |
| Dependency check | ก่อนลบตรวจว่ามีแถวที่ยังไม่ถูกลบอ้างถึงหรือไม่ (409) — FK RESTRICT เป็นด่านสุดท้าย |
| Uniqueness | use case ตรวจซ้ำเพื่อให้ error อ่านง่าย แต่ UNIQUE ใน DB คือตัวตัดสินจริง (repository แปลง unique violation → domain error) |
| ลำดับชั้น | BU / แผนกตรวจวนลูปด้วย recursive CTE (คิวรีเดียว) ก่อนบันทึก |
| ข้าม module | FK อยู่ภายใน module เท่านั้น — identity เก็บ `company_id` โดยไม่มี FK ไป `organization_companies` เพื่อให้ module แยก schema ได้อิสระ |
| Timestamp | `created_at` / `updated_at` เป็นเรื่องของ persistence (GORM ตั้งให้) — entity ไม่รู้ |

## 3.5 Query pattern

- List ทุกตัว: คิวรีเดียวได้ทั้งหน้าและ `total` ด้วย `COUNT(*) OVER()`; นับแยกเฉพาะเมื่อขอหน้าที่เกินหน้าสุดท้าย
- ข้อมูลที่อ้างถึง (parent, branch, department ...) ดึงด้วย `LEFT JOIN` คืนเป็น `{id, code, name}`
- ข้อมูลแบบ one-to-many (เช่น role ของสมาชิก, permission ของ role) ดึงคิวรีที่สองแบบ `IN (ids ของหน้านั้น)` — ไม่ใช่ N+1
- `GET /me/companies` ใช้ 2 คิวรี เพราะข้อมูลอยู่คนละ module (JOIN ข้าม module ไม่ได้):
  1. identity: `company_id` ที่ผู้ใช้เป็นสมาชิก
  2. organization: `WHERE id IN (...)` + ค้นหา / เรียง / แบ่งหน้าใน DB
- การเขียนข้อมูลของบริษัทอ่าน `status` ของบริษัทเพิ่ม 1 คิวรี (primary key) เพื่อบังคับกฎ inactive = อ่านอย่างเดียว
- `ORDER BY` สร้างจาก whitelist ของ sort key เสมอ และมี tie-breaker (`id`) ให้การแบ่งหน้านิ่ง
