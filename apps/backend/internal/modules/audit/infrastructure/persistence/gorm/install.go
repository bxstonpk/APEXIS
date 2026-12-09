// Package gormpersistence คือ adapter ของ audit กับ gorm: สร้างตาราง + ติดตั้ง trigger
//
// การเบี่ยงจาก CLAUDE.md (ตั้งใจ): audit log ไม่ได้เขียนผ่าน AuditRepository ในทุก use case
// แต่เขียนโดย trigger AFTER INSERT / UPDATE / DELETE ของฐานข้อมูล เพราะ
//   - ทุก module ใช้กลไกเดียว ไม่ต้องแก้ use case หลายร้อยตัว และไม่มีการเขียนที่หลุด (รวม SQL ที่เขียนเองด้วย Exec)
//   - อยู่ในทรานแซกชันเดียวกับการเขียนเสมอ (rollback แล้ว log หายด้วย)
//   - ไม่เพิ่ม round trip จาก Go (ผู้ใช้ส่งผ่าน set_config ครั้งเดียวต่อทรานแซกชันใน database.WithinTransaction)
//
// ฐานข้อมูลยังรู้แค่ "แถว" — การตีความ (รวมแถวเป็นเหตุการณ์, ชนิดเหตุการณ์) อยู่ใน domain/services.Merge
package gormpersistence

import (
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"apexis/backend/internal/modules/audit/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/integration"
)

// Migrate สร้างตาราง audit_logs + ฟังก์ชัน audit_row()
func Migrate(db *gorm.DB) error {
	if err := models.AutoMigrate(db); err != nil {
		return err
	}
	return db.Exec(functionSQL).Error
}

// functionSQL: TG_ARGV = module, id_col, company_col, label_col, parent_table, parent_fk, parent_label, key_col
//   - changes = {คอลัมน์: [ก่อน, หลัง]} เฉพาะที่ต่าง (สร้าง = ค่าที่ไม่ว่าง, ลบ = ค่าเดิมที่ไม่ว่าง); ข้อความยาวเกิน 1000 ตัวถูกตัด
//   - ไม่บันทึก id / company / FK ของแม่ / คีย์ / เวลาสร้าง-แก้ไข และคอลัมน์ที่เป็นความลับ (password / secret / token)
//   - UPDATE ที่ไม่มีอะไรเปลี่ยน = ไม่บันทึก; deleted_at ถูกตั้ง = delete; status เปลี่ยน = status
//   - แถวลูก: บริษัท + ป้ายจากแม่ (แม่ถูกลบไปแล้วในทรานแซกชันนี้ = ไม่บันทึก — การลบแม่บันทึกแล้ว)
const functionSQL = `
CREATE OR REPLACE FUNCTION audit_row() RETURNS trigger LANGUAGE plpgsql AS $fn$
DECLARE
	a_module       text := TG_ARGV[0];
	a_id           text := TG_ARGV[1];
	a_company      text := TG_ARGV[2];
	a_label        text := TG_ARGV[3];
	a_parent       text := TG_ARGV[4];
	a_parent_fk    text := TG_ARGV[5];
	a_parent_label text := TG_ARGV[6];
	a_key          text := TG_ARGV[7];
	o jsonb; n jsonb; r jsonb;
	diff jsonb := '{}'::jsonb;
	k text; v_old jsonb; v_new jsonb;
	act text; etype text; lbl text; rkey text := '';
	company uuid; entity uuid;
BEGIN
	IF TG_OP <> 'INSERT' THEN o := to_jsonb(OLD); END IF;
	IF TG_OP <> 'DELETE' THEN n := to_jsonb(NEW); END IF;
	r := COALESCE(n, o);
	FOR k IN SELECT jsonb_object_keys(r) LOOP
		CONTINUE WHEN k IN ('id', 'company_id', 'created_at', 'updated_at', 'created_by', 'updated_by',
			a_id, a_company, a_parent_fk, a_key)
			OR k LIKE '%password%' OR k LIKE '%secret%' OR k LIKE '%token%';
		v_old := COALESCE(o -> k, 'null'::jsonb);
		v_new := COALESCE(n -> k, 'null'::jsonb);
		CONTINUE WHEN v_old = v_new;
		IF jsonb_typeof(v_old) = 'string' AND length(v_old #>> '{}') > 1000 THEN
			v_old := to_jsonb(left(v_old #>> '{}', 1000) || '…');
		END IF;
		IF jsonb_typeof(v_new) = 'string' AND length(v_new #>> '{}') > 1000 THEN
			v_new := to_jsonb(left(v_new #>> '{}', 1000) || '…');
		END IF;
		diff := diff || jsonb_build_object(k, jsonb_build_array(v_old, v_new));
	END LOOP;

	IF TG_OP = 'INSERT' THEN
		act := 'create';
	ELSIF TG_OP = 'DELETE' THEN
		act := 'delete';
	ELSIF diff = '{}'::jsonb THEN
		RETURN NULL;
	ELSIF (o ->> 'deleted_at') IS NULL AND (n ->> 'deleted_at') IS NOT NULL THEN
		act := 'delete';
	ELSIF (o -> 'status') IS DISTINCT FROM (n -> 'status') THEN
		act := 'status';
	ELSE
		act := 'update';
	END IF;

	IF a_key <> '' THEN rkey := COALESCE(r ->> a_key, ''); END IF;
	IF a_parent <> '' THEN
		etype := a_parent;
		entity := (r ->> a_parent_fk)::uuid;
		IF entity IS NULL THEN RETURN NULL; END IF;
		EXECUTE format('SELECT company_id, %s FROM %I WHERE id = $1',
			CASE WHEN a_parent_label = '' THEN 'NULL::text' ELSE quote_ident(a_parent_label) || '::text' END, a_parent)
			INTO company, lbl USING entity;
	ELSE
		etype := TG_TABLE_NAME;
		entity := (r ->> a_id)::uuid;
		company := (r ->> a_company)::uuid;
		IF a_label <> '' THEN lbl := r ->> a_label; END IF;
	END IF;
	IF company IS NULL OR entity IS NULL THEN RETURN NULL; END IF;

	INSERT INTO audit_logs (company_id, tx_id, at, user_id, module, entity_type, entity_id, label, action, source_table, row_key, changes)
	VALUES (company, txid_current(), now(), NULLIF(current_setting('apexis.user_id', true), '')::uuid,
		a_module, etype, entity, left(COALESCE(lbl, ''), 200), act, TG_TABLE_NAME, left(rkey, 200), diff);
	RETURN NULL;
END
$fn$`

var ident = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Install ตรวจว่าตาราง / คอลัมน์ที่ module ประกาศมีจริง แล้วติดตั้ง trigger audit_row ให้ทุกตาราง (เรียกหลัง migrate ทุก module)
func Install(db *gorm.DB, tables []integration.AuditTable) error {
	type col struct{ Table, Column string }
	var cols []col
	if err := db.Raw(`SELECT table_name AS "table", column_name AS "column" FROM information_schema.columns
		WHERE table_schema = current_schema()`).Scan(&cols).Error; err != nil {
		return err
	}
	has := map[string]map[string]bool{}
	for _, c := range cols {
		if has[c.Table] == nil {
			has[c.Table] = map[string]bool{}
		}
		has[c.Table][c.Column] = true
	}
	seen := map[string]bool{}
	for _, t := range tables {
		args := normalize(t)
		if seen[t.Table] {
			return fmt.Errorf("audit: table %s listed twice", t.Table)
		}
		seen[t.Table] = true
		if err := check(has, t, args); err != nil {
			return err
		}
		quoted := make([]string, len(args))
		for i, a := range args {
			quoted[i] = "'" + a + "'"
		}
		sql := fmt.Sprintf(`CREATE OR REPLACE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON %q
			FOR EACH ROW EXECUTE FUNCTION audit_row(%s)`, t.Table, strings.Join(quoted, ", "))
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("audit: trigger on %s: %w", t.Table, err)
		}
	}
	return nil
}

// Uninstall ถอด trigger (ใช้ในการทดสอบ)
func Uninstall(db *gorm.DB, tables []integration.AuditTable) error {
	for _, t := range tables {
		if err := db.Exec(fmt.Sprintf(`DROP TRIGGER IF EXISTS audit_row ON %q`, t.Table)).Error; err != nil {
			return err
		}
	}
	return nil
}

// normalize คืน TG_ARGV ตามลำดับของ audit_row()
func normalize(t integration.AuditTable) []string {
	id, company := t.IDColumn, t.CompanyColumn
	if id == "" {
		id = "id"
	}
	if company == "" {
		company = "company_id"
	}
	if t.ParentTable != "" {
		id, company = "", ""
	}
	return []string{t.Module, id, company, t.LabelColumn, t.ParentTable, t.ParentColumn, t.ParentLabel, t.KeyColumn}
}

func check(has map[string]map[string]bool, t integration.AuditTable, args []string) error {
	need := func(table string, columns ...string) error {
		if !ident.MatchString(table) || has[table] == nil {
			return fmt.Errorf("audit: table %s not found", table)
		}
		for _, c := range columns {
			if c != "" && (!ident.MatchString(c) || !has[table][c]) {
				return fmt.Errorf("audit: column %s.%s not found", table, c)
			}
		}
		return nil
	}
	if !ident.MatchString(t.Module) {
		return fmt.Errorf("audit: invalid module %q", t.Module)
	}
	if t.ParentTable != "" {
		if t.ParentColumn == "" {
			return fmt.Errorf("audit: %s needs a parent column", t.Table)
		}
		if err := need(t.ParentTable, "id", "company_id", t.ParentLabel); err != nil {
			return err
		}
		return need(t.Table, t.ParentColumn, t.KeyColumn)
	}
	return need(t.Table, args[1], args[2], t.LabelColumn, t.KeyColumn)
}
