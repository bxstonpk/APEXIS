// Package audit คือประวัติการเปลี่ยนแปลงข้อมูล (audit log) ของทุก module
//
// การบันทึก: trigger audit_row() ของฐานข้อมูลบนทุกตารางที่ module ประกาศใน AuditTables() (ดู integration.AuditTable)
// บันทึกในทรานแซกชันเดียวกับการเขียน พร้อมผู้ใช้ที่ database.WithinTransaction ตั้งไว้ (apexis.user_id)
// การอ่าน: GET /audit-events — รวมแถวของทรานแซกชันเดียวกันเป็นเหตุการณ์ (สร้าง / แก้ไข / เปลี่ยนสถานะ / ลบ) พร้อมค่าก่อน-หลัง
package audit

import (
	"context"
	nethttp "net/http"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/audit/application/usecases"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
	gp "apexis/backend/internal/modules/audit/infrastructure/persistence/gorm"
	gormrepo "apexis/backend/internal/modules/audit/infrastructure/persistence/gorm/repositories"
	"apexis/backend/internal/modules/audit/infrastructure/services"
	audithttp "apexis/backend/internal/modules/audit/presentation/http"
	"apexis/backend/internal/modules/audit/presentation/http/handlers"
	"apexis/backend/internal/platform/integration"
)

// Identity คือสิ่งที่ audit ต้องการจาก identity module (*identity.Module implement)
type Identity interface {
	Authenticate(next nethttp.Handler) nethttp.Handler
	CurrentUserID(ctx context.Context) (uuid.UUID, bool)
	Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
	MemberNames(ctx context.Context, companyID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

type Module struct {
	UseCases *usecases.UseCases
	identity Identity
	handler  *handlers.Handler
}

func New(db *gorm.DB, identity Identity) *Module {
	idAdapter := services.NewIdentity(identity)
	uc := usecases.New(usecases.Deps{Auth: idAdapter, Members: idAdapter, Logs: gormrepo.NewLogRepository(db)})
	return &Module{UseCases: uc, identity: identity, handler: handlers.NewHandler(uc, identity.CurrentUserID)}
}

func (m *Module) RegisterRoutes(mux *nethttp.ServeMux) {
	audithttp.RegisterRoutes(mux, m.handler, m.identity.Authenticate)
}

// Migrate สร้างตาราง audit_logs + ฟังก์ชัน trigger แล้วติดตั้ง trigger ให้ตารางของทุก module
// ต้องเรียกหลัง Migrate ของทุก module (ตรวจว่าตาราง / คอลัมน์ที่ประกาศมีจริง — ไม่มี = error ตอนเริ่มโปรแกรม)
func Migrate(db *gorm.DB, tables ...[]integration.AuditTable) error {
	if err := gp.Migrate(db); err != nil {
		return err
	}
	return gp.Install(db, flatten(tables))
}

// Uninstall ถอด trigger ออกจากตาราง (ใช้ในการทดสอบ เพื่อไม่ให้กระทบการทดสอบของ module อื่นที่ใช้ฐานข้อมูลเดียวกัน)
func Uninstall(db *gorm.DB, tables ...[]integration.AuditTable) error {
	return gp.Uninstall(db, flatten(tables))
}

func flatten(tables [][]integration.AuditTable) []integration.AuditTable {
	var all []integration.AuditTable
	for _, t := range tables {
		all = append(all, t...)
	}
	return all
}

// Permissions คือรหัสสิทธิ์ทั้งหมดของ module นี้ — main.go ลงทะเบียนกับ platform/permissions
func (m *Module) Permissions() []string {
	out := make([]string, len(vo.AllPermissions))
	for i, p := range vo.AllPermissions {
		out[i] = string(p)
	}
	return out
}
