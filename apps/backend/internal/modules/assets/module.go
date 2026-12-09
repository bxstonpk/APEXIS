// Package assets คือทรัพย์สินถาวร: หมวดทรัพย์สิน, ทะเบียนทรัพย์สิน, ค่าเสื่อมราคาวิธีเส้นตรง (รายการประจำเดือน),
// โอนย้ายแผนก / สถานที่ และการขาย / ตัดจำหน่าย
//
// ทรัพย์สินขึ้นทะเบียนจากบรรทัดเดบิตบัญชีราคาทุนของรายการบัญชีที่ผ่านแล้ว (ซื้อ / รับสินค้า / จ่ายเงิน / เงินสดย่อย / บันทึกเอง)
// จึงไม่ลงบัญชีซ้ำ — หรือยกมา (ยอดอยู่ในยอดยกมาของบัญชีแล้ว)
//   - ค่าเสื่อมประจำเดือน: Dr ค่าเสื่อมราคา (ตามแผนก) / Cr ค่าเสื่อมราคาสะสม — วันสิ้นเดือน
//   - จำหน่าย: Dr ค่าเสื่อมถึงวันจำหน่าย, Dr ค่าเสื่อมสะสม, Dr กำไร (ขาดทุน) จากการจำหน่าย (มูลค่าตามบัญชี) / Cr ราคาทุน
//     รายได้จากการขายออกใบกำกับภาษีในระบบขาย (เงินรับในการเงิน) เครดิตบัญชีกำไร (ขาดทุน) จากการจำหน่ายบัญชีเดียวกัน
//
// พึ่งพา module อื่นผ่าน interface เท่านั้น: identity (สิทธิ์), organization (บริษัท / งวด / เลขที่ / แผนก), ledger (บัญชี / ลงรายการ),
// purchasing (เอกสารซื้อของบรรทัดที่มา — แสดงในรายการรอขึ้นทะเบียน)
package assets

import (
	"context"
	nethttp "net/http"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/assets/application/usecases"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	gp "apexis/backend/internal/modules/assets/infrastructure/persistence/gorm"
	gormrepo "apexis/backend/internal/modules/assets/infrastructure/persistence/gorm/repositories"
	"apexis/backend/internal/modules/assets/infrastructure/services"
	assetshttp "apexis/backend/internal/modules/assets/presentation/http"
	"apexis/backend/internal/modules/assets/presentation/http/handlers"
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/reports"
)

// Identity คือสิ่งที่ assets ต้องการจาก identity module (*identity.Module implement)
type Identity interface {
	Authenticate(next nethttp.Handler) nethttp.Handler
	CurrentUserID(ctx context.Context) (uuid.UUID, bool)
	Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
}

type (
	Organization = services.OrganizationAccess
	Ledger       = services.LedgerAccess
	Purchasing   = services.PurchasingAccess
)

type Module struct {
	UseCases *usecases.UseCases
	identity Identity
	handler  *handlers.Handler
}

// purchasing = nil ได้ (ไม่แสดงเอกสารซื้อของบรรทัดที่มา)
func New(db *gorm.DB, identity Identity, org Organization, ledger Ledger, purchasing Purchasing) *Module {
	org.RegisterDocumentTypes(DocumentTypes()...)
	uc := usecases.New(usecases.Deps{
		Tx:         gp.NewTransactionManager(db),
		Auth:       services.NewIdentity(identity),
		Org:        services.NewOrganization(org),
		Ledger:     services.NewLedger(ledger),
		Purchasing: services.NewPurchasing(purchasing),
		Settings:   gormrepo.NewSettingsRepository(db),
		Categories: gormrepo.NewCategoryRepository(db),
		Assets:     gormrepo.NewAssetRepository(db),
		Runs:       gormrepo.NewRunRepository(db),
		Sequence:   gormrepo.NewSequenceRepository(),
		Reports:    gormrepo.NewReportRepository(db),
	})
	return &Module{UseCases: uc, identity: identity, handler: handlers.NewHandler(uc, identity.CurrentUserID)}
}

func (m *Module) RegisterRoutes(mux *nethttp.ServeMux) {
	assetshttp.RegisterRoutes(mux, m.handler, m.identity.Authenticate)
}

// RegisterReports ลงทะเบียน book ของทรัพย์สินกับ GET /reports?book=
func (m *Module) RegisterReports(reg *reports.Registry) {
	assetshttp.RegisterReports(reg, m.handler)
}

// DocumentTypes คือชนิดเอกสารของทรัพย์สินที่ตั้งรูปแบบเลขที่ได้ (ลงทะเบียนกับ organization ตอน New)
func DocumentTypes() []integration.DocumentType {
	out := make([]integration.DocumentType, len(vo.DocTypes))
	for i, t := range vo.DocTypes {
		out[i] = integration.DocumentType{Key: string(t), Name: t.Name(), DefaultPrefix: t.Prefix()}
	}
	return out
}

// Migrate สร้างตารางของ assets
func Migrate(db *gorm.DB) error { return gp.Migrate(db) }

// ProvisionCompany ตั้งค่า + หมวดทรัพย์สินเริ่มต้นของบริษัทใหม่จากผังบัญชีมาตรฐาน
// ลงทะเบียนเป็น hook ของ organization.Module.OnCompanyCreated หลัง ledger — ทำงานใน transaction ของการสร้างบริษัท
func (m *Module) ProvisionCompany(ctx context.Context, c integration.NewCompany) error {
	return m.UseCases.Settings.Provision(ctx, vo.CompanyID(c.ID))
}

// ProvisionExisting ตั้งค่าให้บริษัทที่สร้างก่อนมี module นี้ (เรียกตอนเริ่มโปรแกรม — ทำซ้ำได้)
func (m *Module) ProvisionExisting(ctx context.Context) (int, error) {
	return m.UseCases.Settings.ProvisionExisting(ctx)
}

// Permissions คือรหัสสิทธิ์ทั้งหมดของ module นี้ — main.go ลงทะเบียนกับ platform/permissions
func (m *Module) Permissions() []string {
	out := make([]string, len(vo.AllPermissions))
	for i, p := range vo.AllPermissions {
		out[i] = string(p)
	}
	return out
}

// AuditTables: ตารางของ assets ที่บันทึก audit log (module audit ติดตั้ง trigger ให้ — ดู integration.AuditTable)
func AuditTables() []integration.AuditTable {
	r, c, k := integration.AuditRoot, integration.AuditChild, integration.AuditCompany
	return []integration.AuditTable{
		k("assets", "fixed_asset_settings", ""),
		r("assets", "fixed_asset_categories", "code"),
		r("assets", "fixed_assets", "asset_no"),
		c("assets", "fixed_asset_transfers", "fixed_assets", "asset_id", "asset_no", ""),
		r("assets", "fixed_asset_depreciation_runs", "document_no"),
	}
}
