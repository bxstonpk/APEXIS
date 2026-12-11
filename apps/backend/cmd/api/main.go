package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"gorm.io/gorm"

	"apexis/backend/internal/modules/assets"
	"apexis/backend/internal/modules/audit"
	"apexis/backend/internal/modules/finance"
	"apexis/backend/internal/modules/hr"
	"apexis/backend/internal/modules/identity"
	"apexis/backend/internal/modules/inventory"
	"apexis/backend/internal/modules/ledger"
	"apexis/backend/internal/modules/manufacturing"
	"apexis/backend/internal/modules/organization"
	"apexis/backend/internal/modules/pettycash"
	"apexis/backend/internal/modules/purchasing"
	"apexis/backend/internal/modules/sales"
	"apexis/backend/internal/modules/taxregistry"
	"apexis/backend/internal/platform/config"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/migrate"
	"apexis/backend/internal/platform/permissions"
	"apexis/backend/internal/platform/reports"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// apexis-api reset-password <email> — ตั้งรหัสผ่านชั่วคราว (อ่านจาก stdin) ให้บัญชีที่ลืมรหัสผ่าน แล้วจบโปรแกรม
	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		if err := runResetPassword(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "reset-password:", err)
			os.Exit(1)
		}
		return
	}
	// apexis-api migrate status — แสดงสถานะ migration แล้วจบ (apexis-api migrate = รัน migration แล้วจบ — ดู run)
	if len(os.Args) > 2 && os.Args[1] == "migrate" && os.Args[2] == "status" {
		if err := migrationStatus(os.Stdout); err != nil {
			logger.Error("migrate status", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(logger); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	// รันได้ทั้งจาก apps/backend และจาก root ของ repo
	if err := config.LoadDotEnv(".env", "../../.env"); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := database.Open(cfg.Database)
	if err != nil {
		return err
	}
	if err := runMigrations(db, logger); err != nil {
		return err
	}
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		// api migrate: รัน migration แล้วจบ (ใช้ก่อน deploy / ตรวจ schema) — api migrate status: แสดงสถานะเท่านั้น
		return nil
	}

	mux, identityModule, err := newApp(db, appConfig{
		JWTSecret: []byte(cfg.JWTSecret), JWTTTL: cfg.JWTTTL, JWTIssuer: cfg.JWTIssuer, VatRegistryURL: cfg.VatRegistryURL,
	}, logger)
	if err != nil {
		return err
	}
	if err := seedInitialAdmin(identityModule, cfg.InitialAdmin, logger); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// appConfig: ค่าที่ newApp ใช้ (แยกจาก config.Config เพื่อให้ test ระบบสร้าง app ได้โดยไม่ต้องมี env)
type appConfig struct {
	JWTSecret      []byte
	JWTTTL         time.Duration
	JWTIssuer      string
	VatRegistryURL string
	BcryptCost     int // 0 = ค่าเริ่มต้นของ identity
}

// newApp ประกอบทุก module + route + hook + รายงาน + รายการสิทธิ์ (ใช้ทั้ง server จริงและ test ระบบทั้งหมด)
func newApp(db *gorm.DB, cfg appConfig, logger *slog.Logger) (*http.ServeMux, *identity.Module, error) {
	identityModule, err := identity.New(db, identity.Config{
		JWTSecret:  cfg.JWTSecret,
		TokenTTL:   cfg.JWTTTL,
		BcryptCost: cfg.BcryptCost,
		JWTIssuer:  cfg.JWTIssuer,
		Logger:     logger,
	})
	if err != nil {
		return nil, nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	identityModule.RegisterRoutes(mux)
	// module อื่นของ ERP ลงทะเบียนตรงนี้ และพึ่งพา identity ผ่าน public API ของ identityModule
	organizationModule := organization.New(db, identityModule)
	organizationModule.RegisterRoutes(mux)
	ledgerModule := ledger.New(db, identityModule, organizationModule)
	ledgerModule.RegisterRoutes(mux)
	inventoryModule := inventory.New(db, identityModule, organizationModule, ledgerModule)
	inventoryModule.RegisterRoutes(mux)
	purchasingModule := purchasing.New(db, identityModule, organizationModule, ledgerModule, inventoryModule)
	purchasingModule.RegisterRoutes(mux)
	// รายงานจุดสั่งซื้อของคลังใช้จำนวนค้างรับของใบสั่งซื้อ (จัดซื้อพึ่งพา inventory จึงผูกภายหลัง)
	inventoryModule.UsePurchasing(purchasingModule)
	salesModule := sales.New(db, identityModule, organizationModule, ledgerModule, inventoryModule)
	salesModule.RegisterRoutes(mux)
	// เงินสดย่อย: บันทึกเอกสาร (กองทุน / ใบสำคัญจ่าย / คำขอเบิกชดเชย) — การเงินเป็นคนจ่ายคำขอ
	pettyCashModule := pettycash.New(db, identityModule, organizationModule, ledgerModule)
	pettyCashModule.RegisterRoutes(mux)
	// การเงินเป็นเจ้าของเงินเข้า-ออกทั้งหมด — ตัดยอดใบแจ้งหนี้ผ่าน public API ของ sales / purchasing, จ่ายคำขอเงินสดย่อย
	// บุคคล (ผู้รับเหมา): ลงงาน / ใบสรุปค่าแรง (ตั้งค้างจ่าย) — การเงินจ่ายค่าแรง (ใบจ่าย kind=contractor)
	hrModule := hr.New(db, identityModule, organizationModule, ledgerModule, pettyCashModule)
	hrModule.RegisterRoutes(mux)
	financeModule := finance.New(db, identityModule, organizationModule, ledgerModule, salesModule, purchasingModule, pettyCashModule, hrModule)
	financeModule.RegisterRoutes(mux)
	// การผลิต (เฉพาะบริษัทประเภทผลิต): สูตร / ใบสั่งผลิต — สต็อกผ่าน inventory, ลงบัญชีผ่าน ledger (ระบบต่อเนื่อง)
	manufacturingModule := manufacturing.New(db, identityModule, organizationModule, ledgerModule, inventoryModule)
	manufacturingModule.RegisterRoutes(mux)
	// ทรัพย์สินถาวร: ขึ้นทะเบียนจากบรรทัดบัญชีราคาทุนที่ผ่านแล้ว / ยกมา, ค่าเสื่อมประจำเดือน, โอนย้าย, ขาย / ตัดจำหน่าย
	assetsModule := assets.New(db, identityModule, organizationModule, ledgerModule, purchasingModule)
	assetsModule.RegisterRoutes(mux)
	// ประวัติการเปลี่ยนแปลงข้อมูลของทุก module (อ่านอย่างเดียว)
	auditModule := audit.New(db, identityModule)
	auditModule.RegisterRoutes(mux)
	// ตั้งค่าบริษัทใหม่ใน transaction เดียวกับการสร้างบริษัท: ผังบัญชีมาตรฐานตามประเภทธุรกิจก่อน แล้วค่าตั้งของแต่ละ module
	organizationModule.OnCompanyCreated(ledgerModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(salesModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(purchasingModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(inventoryModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(financeModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(manufacturingModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(pettyCashModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(hrModule.ProvisionCompany)
	organizationModule.OnCompanyCreated(assetsModule.ProvisionCompany)
	// บริษัทที่สร้างก่อนมี module hr: เติมค่าตั้งการลงบัญชีค่าแรง + ประเภทเงินบวก / หักมาตรฐาน (ครั้งเดียว — ทำซ้ำได้)
	if n, err := hrModule.ProvisionExisting(context.Background()); err != nil {
		return nil, nil, err
	} else if n > 0 {
		logger.Info("hr settings provisioned for existing companies", "companies", n)
	}
	// บริษัทที่สร้างก่อนมี module ทรัพย์สิน: ค่าตั้ง + หมวดทรัพย์สินเริ่มต้น (ครั้งเดียว — ทำซ้ำได้)
	if n, err := assetsModule.ProvisionExisting(context.Background()); err != nil {
		return nil, nil, err
	} else if n > 0 {
		logger.Info("fixed asset settings provisioned for existing companies", "companies", n)
	}
	// สร้างปีบัญชีใหม่ -> ผ่านรายการกลับอัตโนมัติของรายการปรับปรุงที่รอปีนั้น (transaction เดียวกัน)
	organizationModule.OnFiscalYearCreated(ledgerModule.FiscalYearCreated)
	// ค้นหาผู้จด VAT จากกรมสรรพากร (เติมฟอร์มลูกค้า / ผู้ขาย) — ใช้ได้เมื่อจัดการลูกค้าหรือผู้ขายได้
	taxregistry.New(identityModule, cfg.VatRegistryURL, []string{"sales.customer:manage", "purchasing.supplier:manage"}).RegisterRoutes(mux)

	// รายงานทุก module ผ่าน endpoint เดียว: GET /reports?book=... (หน้ารายงานของ frontend เป็นหน้าเดียว)
	reportBooks := reports.NewRegistry()
	ledgerModule.RegisterReports(reportBooks)
	inventoryModule.RegisterReports(reportBooks)
	purchasingModule.RegisterReports(reportBooks)
	salesModule.RegisterReports(reportBooks)
	financeModule.RegisterReports(reportBooks)
	manufacturingModule.RegisterReports(reportBooks)
	pettyCashModule.RegisterReports(reportBooks)
	hrModule.RegisterReports(reportBooks)
	assetsModule.RegisterReports(reportBooks)
	mux.Handle("GET /api/v1/companies/{companyID}/reports", identityModule.Authenticate(reportBooks))

	// รายการสิทธิ์ทั้งหมด (หน้ากำหนดบทบาทของ frontend) — แต่ละ module ลงทะเบียนของตัวเอง
	permissionCatalog := permissions.NewCatalog()
	for _, m := range []interface{ Permissions() []string }{
		salesModule, purchasingModule, inventoryModule, manufacturingModule, ledgerModule, financeModule, pettyCashModule, hrModule, assetsModule,
		organizationModule, identityModule, auditModule,
	} {
		permissionCatalog.Register(m.Permissions()...)
	}
	mux.Handle("GET /api/v1/permissions", identityModule.Authenticate(permissionCatalog))
	return mux, identityModule, nil
}

// initialAdminName คือชื่อที่แสดงของผู้ดูแลระบบที่ seed (แก้ได้ภายหลังในระบบ)
const initialAdminName = "Administrator"

// seedInitialAdmin สร้างผู้ดูแลระบบจาก INITIAL_ADMIN_* ถ้ายังไม่มี — ไม่ตั้งค่า = ข้าม
// ผู้ใช้ที่ active สร้างบริษัทได้และเป็น owner (สิทธิ์ทุกอย่าง) ของบริษัทที่สร้าง
func seedInitialAdmin(identityModule *identity.Module, admin config.InitialAdmin, logger *slog.Logger) error {
	if admin.Email == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	created, err := identityModule.SeedUser(ctx, admin.Email, initialAdminName, admin.Password)
	if err != nil {
		return fmt.Errorf("seed initial admin (INITIAL_ADMIN_USERNAME must be an email, INITIAL_ADMIN_PASSWORD 8-72 characters): %w", err)
	}
	if created {
		logger.Info("initial admin created", "email", admin.Email)
	} else {
		logger.Info("initial admin already exists", "email", admin.Email)
	}
	return nil
}

// runResetPassword: owner / ผู้ดูแลระบบลืมรหัสผ่าน (ไม่มีผู้ดูแลคนอื่นรีเซ็ตให้) — ผู้ดูแลเซิร์ฟเวอร์รันคำสั่งนี้
// รหัสผ่านชั่วคราวอ่านจาก stdin (ไม่อยู่ใน argument / ประวัติคำสั่ง) และผู้ใช้ต้องเปลี่ยนรหัสผ่านเองหลังเข้าสู่ระบบ
func runResetPassword(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: apexis-api reset-password <email>  (temporary password from stdin)")
	}
	fmt.Fprint(stdout, "temporary password: ")
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	password := strings.TrimRight(line, "\r\n")
	fmt.Fprintln(stdout)

	if err := config.LoadDotEnv(".env", "../../.env"); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.Database)
	if err != nil {
		return err
	}
	// schema ต้องเป็นเวอร์ชันล่าสุดก่อนแก้ข้อมูล (เช่นฐานข้อมูลใหม่ที่ยังไม่เคยเริ่ม server)
	if _, err := migrate.Run(context.Background(), db, migrations()); err != nil {
		return err
	}
	identityModule, err := identity.New(db, identity.Config{
		JWTSecret: []byte(cfg.JWTSecret),
		TokenTTL:  cfg.JWTTTL,
		JWTIssuer: cfg.JWTIssuer,
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := identityModule.ResetPassword(ctx, args[0], password); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "password reset — the user must change it after signing in")
	return nil
}

// runMigrations: รัน schema migration ที่ยังไม่ได้รัน (ดู migrations.go)
func runMigrations(db *gorm.DB, logger *slog.Logger) error {
	res, err := migrate.Run(context.Background(), db, migrations())
	if err != nil {
		return err
	}
	if len(res.Ran) > 0 {
		logger.Info("schema migrations applied", "versions", res.Ran)
	}
	if len(res.Unknown) > 0 {
		logger.Warn("database has schema migrations this build does not know", "versions", res.Unknown)
	}
	return nil
}

// migrationStatus: apexis-api migrate status — เวอร์ชันที่รันแล้ว / ที่รอ (ไม่แก้ schema นอกจากสร้างตาราง schema_migrations)
func migrationStatus(w io.Writer) error {
	if err := config.LoadDotEnv(".env", "../../.env"); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.Database)
	if err != nil {
		return err
	}
	applied, pending, err := migrate.Status(context.Background(), db, migrations())
	if err != nil {
		return err
	}
	for _, a := range applied {
		fmt.Fprintf(w, "applied  %s  %s  %s\n", a.Version, a.AppliedAt.UTC().Format(time.RFC3339), a.Name)
	}
	for _, m := range pending {
		fmt.Fprintf(w, "pending  %s  %s\n", m.Version, m.Name)
	}
	return nil
}
