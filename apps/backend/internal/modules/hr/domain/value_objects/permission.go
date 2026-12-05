package valueobjects

// Permission ของ hr module (รูปแบบเดียวกับ identity: "<resource>:<action>")
type Permission string

const (
	PermContractorRead   Permission = "hr.contractor:read"
	PermContractorManage Permission = "hr.contractor:manage" // ผู้รับเหมา + อัตราค่าจ้าง
	PermTimesheetRead    Permission = "hr.timesheet:read"
	PermTimesheetManage  Permission = "hr.timesheet:manage" // ลงงานรายวัน + งานเหมา
	PermAdvanceRead      Permission = "hr.advance:read"
	PermAdvanceManage    Permission = "hr.advance:manage" // บันทึก / ยกเลิกเงินเบิก (จ่ายจากเงินสดย่อยทันที)
	PermPayRunRead       Permission = "hr.pay_run:read"
	PermPayRunManage     Permission = "hr.pay_run:manage"  // สร้าง / แก้ / ยกเลิกร่าง
	PermPayRunApprove    Permission = "hr.pay_run:approve" // อนุมัติ / ยกเลิกที่อนุมัติแล้ว
	PermSettingsRead     Permission = "hr.settings:read"
	PermSettingsManage   Permission = "hr.settings:manage" // ค่าตั้ง + ประเภทเงินบวก / หัก
	PermReportRead       Permission = "hr.report:read"

	PermEmployeeRead     Permission = "hr.employee:read"
	PermEmployeeManage   Permission = "hr.employee:manage" // พนักงาน + เงินเดือน + ค่าลดหย่อน
	PermAttendanceRead   Permission = "hr.attendance:read"
	PermAttendanceManage Permission = "hr.attendance:manage" // ลงเวลา / OT / ลา
	PermPayrollRead      Permission = "hr.payroll:read"
	PermPayrollManage    Permission = "hr.payroll:manage"  // สร้าง / แก้ / ยกเลิกร่าง + เงินกู้พนักงาน
	PermPayrollApprove   Permission = "hr.payroll:approve" // อนุมัติ / ยกเลิกที่อนุมัติแล้ว
)

func (p Permission) String() string { return string(p) }

// AllPermissions คือสิทธิ์ทั้งหมดของ hr (ลงทะเบียนกับ platform/permissions ผ่าน Module.Permissions)
var AllPermissions = []Permission{
	PermContractorRead, PermContractorManage,
	PermTimesheetRead, PermTimesheetManage,
	PermAdvanceRead, PermAdvanceManage,
	PermPayRunRead, PermPayRunManage, PermPayRunApprove,
	PermSettingsRead, PermSettingsManage,
	PermReportRead,
	PermEmployeeRead, PermEmployeeManage,
	PermAttendanceRead, PermAttendanceManage,
	PermPayrollRead, PermPayrollManage, PermPayrollApprove,
}
