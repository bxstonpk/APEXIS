package valueobjects

// Permission ของ assets module (รูปแบบเดียวกับ identity: "<resource>:<action>")
type Permission string

const (
	PermAssetRead        Permission = "assets.asset:read"
	PermAssetManage      Permission = "assets.asset:manage"  // ขึ้นทะเบียน / แก้ไข / โอนย้าย / ยกเลิก
	PermAssetDispose     Permission = "assets.asset:dispose" // ขาย / ตัดจำหน่าย / ยกเลิกการจำหน่าย
	PermDepreciationPost Permission = "assets.depreciation:post"
	PermSettingsManage   Permission = "assets.settings:manage" // หมวดทรัพย์สิน + ค่าตั้งการลงบัญชี
	PermReportRead       Permission = "assets.report:read"
)

func (p Permission) String() string { return string(p) }

// AllPermissions คือสิทธิ์ทั้งหมดของ assets (ลงทะเบียนกับ platform/permissions ผ่าน Module.Permissions)
var AllPermissions = []Permission{
	PermAssetRead,
	PermAssetManage,
	PermAssetDispose,
	PermDepreciationPost,
	PermSettingsManage,
	PermReportRead,
}
