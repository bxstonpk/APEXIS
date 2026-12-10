// Package identity ประกอบ (wire) ทุก layer ของ module เข้าด้วยกัน
// main.go เรียกแค่ identity.New(...) แล้ว RegisterRoutes
package identity

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/identity/application/dto"
	"apexis/backend/internal/modules/identity/application/usecases"
	domain "apexis/backend/internal/modules/identity/domain/errors"
	vo "apexis/backend/internal/modules/identity/domain/value_objects"
	gp "apexis/backend/internal/modules/identity/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/identity/infrastructure/persistence/gorm/models"
	gormrepo "apexis/backend/internal/modules/identity/infrastructure/persistence/gorm/repositories"
	infraservices "apexis/backend/internal/modules/identity/infrastructure/services"
	identityhttp "apexis/backend/internal/modules/identity/presentation/http"
	"apexis/backend/internal/modules/identity/presentation/http/handlers"
	"apexis/backend/internal/platform/integration"
)

type Config struct {
	JWTSecret  []byte
	TokenTTL   time.Duration
	JWTIssuer  string
	BcryptCost int // 0 = default
	Logger     *slog.Logger
}

type Module struct {
	UseCases   *usecases.UseCases
	Middleware *handlers.Middleware // module อื่นใช้ Authenticate / RequireCompany / RequirePermission
	handler    *handlers.Handler
}

func New(db *gorm.DB, cfg Config) (*Module, error) {
	tokens, err := infraservices.NewJWTTokenService(cfg.JWTSecret, cfg.TokenTTL, cfg.JWTIssuer)
	if err != nil {
		return nil, err
	}

	uc := usecases.New(usecases.Deps{
		Users:       gormrepo.NewUserRepository(db),
		Roles:       gormrepo.NewRoleRepository(db),
		Memberships: gormrepo.NewMembershipRepository(db),
		Access:      gormrepo.NewAccessRepository(db),
		Hasher:      infraservices.NewBcryptHasher(cfg.BcryptCost),
		Tokens:      tokens,
		Tx:          gp.NewTransactionManager(db),
		Events:      infraservices.NewLogEventPublisher(cfg.Logger),
	})

	return &Module{
		UseCases:   uc,
		Middleware: handlers.NewMiddleware(tokens, uc.Access),
		handler:    handlers.NewHandler(uc),
	}, nil
}

func (m *Module) RegisterRoutes(mux *nethttp.ServeMux) {
	identityhttp.RegisterRoutes(mux, m.handler, m.Middleware)
}

// ---------- public API สำหรับ module อื่น ----------
//
// module อื่นพึ่งพา identity ผ่าน method ด้านล่างเท่านั้น (ใช้ uuid / string ไม่ผูกกับ type ภายในของ identity)

// Authenticate คือ middleware ตรวจ Bearer token
func (m *Module) Authenticate(next nethttp.Handler) nethttp.Handler {
	return m.Middleware.Authenticate(next)
}

// CurrentUserID คืน user id ของ request ที่ผ่าน Authenticate แล้ว
func (m *Module) CurrentUserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := handlers.UserIDFrom(ctx)
	return uuid.UUID(id), ok
}

// Authorize ตรวจว่า user มี permission ในบริษัทหรือไม่
// คืน (false, nil) เมื่อไม่มีสิทธิ์ทุกกรณี (ไม่ใช่สมาชิก, ถูกระงับ, ผู้ใช้ inactive)
// สถานะของบริษัทไม่ถูกตรวจที่นี่ — เป็นเรื่องของ organization module
// คืน error เฉพาะปัญหาของระบบ — เข้าร่วม transaction ใน ctx ได้
func (m *Module) Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error) {
	_, err := m.UseCases.Access.Authorize(ctx, vo.UserID(userID), vo.CompanyID(companyID), vo.Permission(permission))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, domain.ErrForbidden), errors.Is(err, domain.ErrUserInactive),
		errors.Is(err, domain.ErrMembershipInactive), errors.Is(err, domain.ErrPasswordChangeRequired),
		errors.Is(err, domain.ErrRoleCompanyMismatch):
		return false, nil
	default:
		return false, err
	}
}

// ProvisionCompanyOwner สร้าง role "owner" ของบริษัทใหม่และให้ ownerID เป็นสมาชิก
// organization เรียกภายใน transaction ที่สร้างบริษัท (เข้าร่วม transaction ใน ctx — rollback ไปด้วยกัน)
// คืน (false, nil) เมื่อผู้ใช้ไม่พบหรือไม่ active
func (m *Module) ProvisionCompanyOwner(ctx context.Context, companyID, ownerID uuid.UUID) (bool, error) {
	err := m.UseCases.Tenants.ProvisionOwner(ctx, dto.ProvisionOwnerInput{
		CompanyID: vo.CompanyID(companyID), OwnerID: vo.UserID(ownerID),
	})
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, domain.ErrUserNotFound), errors.Is(err, domain.ErrUserInactive):
		return false, nil
	default:
		return false, err
	}
}

// MemberCompanyIDs คืน id ของบริษัทที่ user เป็นสมาชิก (active)
func (m *Module) MemberCompanyIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := m.UseCases.Tenants.CompanyIDsOf(ctx, vo.UserID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = uuid.UUID(id)
	}
	return out, nil
}

// MemberNames คืนชื่อผู้ใช้ที่เป็นสมาชิก active ของบริษัท (id ที่ไม่ใช่สมาชิกไม่อยู่ในผล)
func (m *Module) MemberNames(ctx context.Context, companyID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	ids := make([]vo.UserID, len(userIDs))
	for i, id := range userIDs {
		ids[i] = vo.UserID(id)
	}
	found, err := m.UseCases.Tenants.MemberNames(ctx, vo.CompanyID(companyID), ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(found))
	for id, n := range found {
		out[uuid.UUID(id)] = n
	}
	return out, nil
}

// SeedUser สร้างผู้ใช้เริ่มต้น (เช่นผู้ดูแลระบบจาก INITIAL_ADMIN_*) ถ้ายังไม่มีอีเมลนี้
// คืน true เมื่อสร้างใหม่, false เมื่อมีอยู่แล้ว (ไม่แก้ไขผู้ใช้เดิม / ไม่รีเซ็ตรหัสผ่าน)
func (m *Module) SeedUser(ctx context.Context, email, name, password string) (bool, error) {
	_, created, err := m.UseCases.Auth.EnsureUser(ctx, dto.RegisterUserInput{Email: email, Name: name, Password: password})
	return created, err
}

// ResetPassword ตั้งรหัสผ่านชั่วคราวให้บัญชี (คำสั่ง reset-password ของเซิร์ฟเวอร์) — ต้องเปลี่ยนเองหลังเข้าสู่ระบบ
func (m *Module) ResetPassword(ctx context.Context, email, password string) error {
	return m.UseCases.Auth.ResetPasswordByOperator(ctx, email, password)
}

// Migrate สร้างตารางของ identity
func Migrate(db *gorm.DB) error { return models.AutoMigrate(db) }

// PermissionRename คือการแปลงสิทธิ์ของบทบาท (From -> To, Keep = คงสิทธิ์เดิมไว้ด้วย)
type PermissionRename = models.PermissionRename

// RenamePermissions แปลงสิทธิ์เดิมของทุกบทบาทเมื่อความรับผิดชอบย้าย module — main.go เรียกหลัง Migrate (ทำซ้ำได้)
func RenamePermissions(db *gorm.DB, rules []PermissionRename) error {
	return models.RenamePermissions(db, rules)
}

// Permissions คือรหัสสิทธิ์ทั้งหมดของ module นี้ — main.go ลงทะเบียนกับ platform/permissions (GET /api/v1/permissions)
func (m *Module) Permissions() []string {
	out := make([]string, len(vo.AllPermissions))
	for i, p := range vo.AllPermissions {
		out[i] = string(p)
	}
	return out
}

// AuditTables: ตารางของ identity ที่บันทึก audit log (module audit ติดตั้ง trigger ให้ — ดู integration.AuditTable)
func AuditTables() []integration.AuditTable {
	r, c := integration.AuditRoot, integration.AuditChild
	return []integration.AuditTable{
		r("identity", "identity_roles", "code"),
		c("identity", "identity_role_permissions", "identity_roles", "role_id", "code", "permission"),
		r("identity", "identity_memberships", ""),
		c("identity", "identity_membership_roles", "identity_memberships", "membership_id", "", "role_id"),
	}
}
