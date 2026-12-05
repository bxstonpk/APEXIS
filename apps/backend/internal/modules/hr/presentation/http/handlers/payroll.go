package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/text/encoding/charmap"

	"apexis/backend/internal/modules/hr/application/dto"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/modules/hr/presentation/http/requests"
	"apexis/backend/internal/modules/hr/presentation/http/responses"
)

// ชื่อ book ของรายงานเงินเดือน (GET /reports?book=...)
const (
	BookPND1            = "hr-pnd1"             // ?month=YYYY-MM
	BookPND1A           = "hr-pnd1a"            // ?year=YYYY[&employee_id=] (ภ.ง.ด.1ก / 50 ทวิ)
	BookSSO             = "hr-sso"              // ?month=YYYY-MM (สปส.1-10)
	BookPayrollRegister = "hr-payroll-register" // ?start_date=&end_date=
	BookLeaveBalances   = "hr-leave-balances"   // ?year=YYYY[&employee_id=]
)

// ---------- ค่าตั้งเงินเดือน ----------

func (h *Handler) GetPayrollSettings(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		s, err := h.uc.Payroll.Settings(r.Context(), a)
		return one(responses.FromPayrollSettings(s), err)
	})
}

func (h *Handler) UpdatePayrollSettings(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		req, err := decode[requests.PayrollSettings](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		s, err := h.uc.Payroll.SaveSettings(r.Context(), in)
		return one(responses.FromPayrollSettings(s), err)
	})
}

// ---------- พนักงาน ----------

func (h *Handler) ListEmployees(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseEmployeeFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Employees.List(r.Context(), a, f)
		return many(res, err, responses.FromEmployee)
	})
}

func (h *Handler) GetEmployee(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		e, err := h.uc.Employees.Get(r.Context(), a, id)
		return one(responses.FromEmployee(e), err)
	})
}

func (h *Handler) CreateEmployee(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Employee](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		e, err := h.uc.Employees.Create(r.Context(), in)
		return one(responses.FromEmployee(e), err)
	})
}

func (h *Handler) UpdateEmployee(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Employee](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		e, err := h.uc.Employees.Update(r.Context(), in, id)
		return one(responses.FromEmployee(e), err)
	})
}

func (h *Handler) ListSalaries(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Employees.Salaries(r.Context(), a, id)
		return one(responses.FromSalaries(rows), err)
	})
}

func (h *Handler) CreateSalary(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Salary](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id)
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Employees.CreateSalary(r.Context(), in)
		return one(responses.FromSalaries(rows), err)
	})
}

func (h *Handler) UpdateSalary(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		eid, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		sid, err := pathID[vo.RateID](r, "salaryID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Salary](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, eid)
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Employees.UpdateSalary(r.Context(), in, sid)
		return one(responses.FromSalaries(rows), err)
	})
}

func (h *Handler) DeleteSalary(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		eid, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		sid, err := pathID[vo.RateID](r, "salaryID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Employees.DeleteSalary(r.Context(), a, eid, sid)
	})
}

func (h *Handler) GetAllowance(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		year, err := requests.ParseYear(r.PathValue("year"))
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Employees.Allowance(r.Context(), a, id, year)
		return one(responses.FromAllowance(out), err)
	})
}

func (h *Handler) SaveAllowance(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.EmployeeID](r, "employeeID")
		if err != nil {
			return nil, err
		}
		year, err := requests.ParseYear(r.PathValue("year"))
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Allowance](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id, year)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Employees.SaveAllowance(r.Context(), in)
		return one(responses.FromAllowance(out), err)
	})
}

// ---------- ลงเวลา / ลา ----------

func (h *Handler) GetTimeSheet(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		d, err := requests.ParseDay(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.TimeSheet(r.Context(), a, d)
		return one(responses.FromTimeSheet(out), err)
	})
}

func (h *Handler) SaveTimeSheet(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		req, err := decode[requests.TimeSheet](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.SaveTimeSheet(r.Context(), in)
		return one(responses.FromTimeSheet(out), err)
	})
}

func (h *Handler) ListLeaves(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseLeaveFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Attendance.Leaves(r.Context(), a, f)
		return many(res, err, responses.FromLeave)
	})
}

func (h *Handler) GetLeave(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.LeaveID](r, "leaveID")
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.Leave(r.Context(), a, id)
		return one(responses.FromLeave(out), err)
	})
}

func (h *Handler) CreateLeave(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Leave](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.CreateLeave(r.Context(), in)
		return one(responses.FromLeave(out), err)
	})
}

func (h *Handler) UpdateLeave(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.LeaveID](r, "leaveID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Leave](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.UpdateLeave(r.Context(), in, id)
		return one(responses.FromLeave(out), err)
	})
}

func (h *Handler) CancelLeave(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.LeaveID](r, "leaveID")
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.CancelLeave(r.Context(), a, id)
		return one(responses.FromLeave(out), err)
	})
}

func (h *Handler) ListLeaveTypes(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		rows, err := h.uc.Attendance.LeaveTypes(r.Context(), a)
		if err != nil {
			return nil, err
		}
		return one(list(rows, responses.FromLeaveType), nil)
	})
}

func (h *Handler) saveLeaveType(w http.ResponseWriter, r *http.Request, status int, withID bool) {
	h.serve(w, r, status, func(a dto.Actor) (any, error) {
		var id *vo.LeaveTypeID
		if withID {
			v, err := pathID[vo.LeaveTypeID](r, "typeID")
			if err != nil {
				return nil, err
			}
			id = &v
		}
		req, err := decode[requests.LeaveType](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Attendance.SaveLeaveType(r.Context(), in, id)
		return one(responses.FromLeaveType(out), err)
	})
}

func (h *Handler) CreateLeaveType(w http.ResponseWriter, r *http.Request) {
	h.saveLeaveType(w, r, http.StatusCreated, false)
}
func (h *Handler) UpdateLeaveType(w http.ResponseWriter, r *http.Request) {
	h.saveLeaveType(w, r, http.StatusOK, true)
}

func (h *Handler) DeleteLeaveType(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.LeaveTypeID](r, "typeID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Attendance.DeleteLeaveType(r.Context(), a, id)
	})
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

func (h *Handler) ListIncomeTypes(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		rows, err := h.uc.Payroll.IncomeTypes(r.Context(), a)
		if err != nil {
			return nil, err
		}
		return one(list(rows, responses.FromIncomeType), nil)
	})
}

func (h *Handler) saveIncomeType(w http.ResponseWriter, r *http.Request, status int, withID bool) {
	h.serve(w, r, status, func(a dto.Actor) (any, error) {
		var id *vo.IncomeTypeID
		if withID {
			v, err := pathID[vo.IncomeTypeID](r, "typeID")
			if err != nil {
				return nil, err
			}
			id = &v
		}
		req, err := decode[requests.IncomeType](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Payroll.SaveIncomeType(r.Context(), in, id)
		return one(responses.FromIncomeType(out), err)
	})
}

func (h *Handler) CreateIncomeType(w http.ResponseWriter, r *http.Request) {
	h.saveIncomeType(w, r, http.StatusCreated, false)
}
func (h *Handler) UpdateIncomeType(w http.ResponseWriter, r *http.Request) {
	h.saveIncomeType(w, r, http.StatusOK, true)
}

func (h *Handler) DeleteIncomeType(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.IncomeTypeID](r, "typeID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Payroll.DeleteIncomeType(r.Context(), a, id)
	})
}

// ---------- เงินกู้ ----------

func (h *Handler) ListLoans(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseLoanFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Payroll.Loans(r.Context(), a, f)
		return many(res, err, responses.FromLoan)
	})
}

func (h *Handler) GetLoan(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.LoanID](r, "loanID")
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Payroll.Loan(r.Context(), a, id)
		return one(responses.FromLoan(out), err)
	})
}

func (h *Handler) CreateLoan(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Loan](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Payroll.CreateLoan(r.Context(), in)
		return one(responses.FromLoan(out), err)
	})
}

func (h *Handler) CancelLoan(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.LoanID](r, "loanID")
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Payroll.CancelLoan(r.Context(), a, id)
		return one(responses.FromLoan(out), err)
	})
}

// ---------- งวดเงินเดือน ----------

func (h *Handler) ListPayrolls(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParsePayrollFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Payroll.List(r.Context(), a, f)
		return many(res, err, responses.FromPayrollRunSummary)
	})
}

func (h *Handler) CreatePayroll(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Payroll](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Payroll.Create(r.Context(), in)
		return one(responses.FromPayrollRun(out), err)
	})
}

func (h *Handler) UpdatePayroll(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.PayrollRunID](r, "payrollID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.PayrollUpdate](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Payroll.Update(r.Context(), in)
		return one(responses.FromPayrollRun(out), err)
	})
}

func (h *Handler) payrollAction(fn func(ctx context.Context, in dto.ByPayroll) (dto.PayrollRun, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := pathID[vo.PayrollRunID](r, "payrollID")
			if err != nil {
				return nil, err
			}
			out, err := fn(r.Context(), dto.ByPayroll{Actor: a, ID: id})
			return one(responses.FromPayrollRun(out), err)
		})
	}
}

func (h *Handler) GetPayroll(w http.ResponseWriter, r *http.Request) {
	h.payrollAction(h.uc.Payroll.Get)(w, r)
}
func (h *Handler) ApprovePayroll(w http.ResponseWriter, r *http.Request) {
	h.payrollAction(h.uc.Payroll.Approve)(w, r)
}
func (h *Handler) CancelPayroll(w http.ResponseWriter, r *http.Request) {
	h.payrollAction(h.uc.Payroll.Cancel)(w, r)
}

// ---------- รายงานเงินเดือน ----------

func (h *Handler) PND1(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		m, err := requests.ParseMonth(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.PayrollReports.PND1(r.Context(), a, m)
		return one(responses.FromTaxReport(out), err)
	})
}

func (h *Handler) PND1A(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		y, e, err := requests.ParseYearQuery(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.PayrollReports.Annual(r.Context(), a, y, e)
		return one(responses.FromTaxReport(out), err)
	})
}

func (h *Handler) SSO(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		m, err := requests.ParseMonth(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.PayrollReports.SSO(r.Context(), a, m)
		return one(responses.FromSSOReport(out), err)
	})
}

func (h *Handler) PayrollRegister(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		from, to, err := requests.ParseRange(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.PayrollReports.Register(r.Context(), a, from, to)
		return one(responses.FromPayrollRegister(out), err)
	})
}

func (h *Handler) LeaveBalances(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		y, e, err := requests.ParseYearQuery(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.PayrollReports.LeaveBalances(r.Context(), a, y, e)
		return one(responses.FromLeaveBalances(out), err)
	})
}

// ---------- ไฟล์ยื่นแบบ (e-Filing) ----------

// download: actor -> fn -> ไฟล์แนบ (ข้อผิดพลาดเป็น JSON ตามปกติ)
func (h *Handler) download(w http.ResponseWriter, r *http.Request, fn func(a dto.Actor) (name string, body []byte, err error)) {
	userID, ok := h.currentUser(r.Context())
	if !ok {
		errorMapper.Write(w, r, errUnauthenticated)
		return
	}
	companyID, err := vo.ParseID[vo.CompanyID](r.PathValue("companyID"))
	if err != nil {
		errorMapper.Write(w, r, err)
		return
	}
	name, body, err := fn(dto.Actor{UserID: vo.UserID(userID), CompanyID: companyID})
	if err != nil {
		errorMapper.Write(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	_, _ = w.Write(body)
}

// ExportPND1: GET /hr-payroll-exports/pnd1?month=YYYY-MM — ใบแนบ ภ.ง.ด.1 (UTF-8, คั่นด้วย |, CRLF)
func (h *Handler) ExportPND1(w http.ResponseWriter, r *http.Request) {
	h.download(w, r, func(a dto.Actor) (string, []byte, error) {
		m, err := requests.ParseMonth(r.URL.Query())
		if err != nil {
			return "", nil, err
		}
		f, err := h.uc.PayrollReports.PND1(r.Context(), a, m)
		return "PND1_" + m.Format("2006-01") + ".txt", []byte(PND1ExportText(f)), err
	})
}

// ExportSSO: GET /hr-payroll-exports/sso?month=YYYY-MM&paid_date=YYYY-MM-DD — สปส.1-10 แบบข้อความความยาวคงที่ (TIS-620)
func (h *Handler) ExportSSO(w http.ResponseWriter, r *http.Request) {
	h.download(w, r, func(a dto.Actor) (string, []byte, error) {
		m, err := requests.ParseMonth(r.URL.Query())
		if err != nil {
			return "", nil, err
		}
		paid := m.AddDate(0, 1, -1)
		if raw := r.URL.Query().Get("paid_date"); raw != "" {
			if paid, err = requests.ParseDay(r.URL.Query()); err != nil {
				return "", nil, err
			}
		}
		f, err := h.uc.PayrollReports.SSO(r.Context(), a, m)
		if err != nil {
			return "", nil, err
		}
		body, err := SSOExportText(f, paid)
		return "SSO_" + m.Format("2006-01") + ".txt", body, err
	})
}

func clean(s string) string {
	return strings.NewReplacer("|", " ", "\r", " ", "\n", " ").Replace(strings.TrimSpace(s))
}

// PND1ExportText: 1 บรรทัด = ลำดับที่|เลขประจำตัวประชาชน|คำนำหน้า|ชื่อ|นามสกุล|ที่อยู่|วันที่จ่าย (วว/ดด/ปปปป พ.ศ.)|
// ประเภทเงินได้ (1 = 40(1) เงินเดือน)|จำนวนเงินที่จ่าย|ภาษีที่หัก|เงื่อนไข (1 = หัก ณ ที่จ่าย) — ทศนิยม 2 ตำแหน่ง, CRLF
func PND1ExportText(f dto.TaxReport) string {
	var b strings.Builder
	for _, l := range f.Rows {
		d := time.Time{}
		if l.PaidDate != nil {
			d = *l.PaidDate
		}
		fmt.Fprintf(&b, "%d|%s|%s|%s|%s|%s|%02d/%02d/%04d|1|%s|%s|1\r\n", l.Seq, clean(l.NationalID), clean(l.Title), clean(l.FirstName),
			clean(l.LastName), clean(l.Address), d.Day(), int(d.Month()), d.Year()+543, l.Income.StringFixed(2), l.Tax.StringFixed(2))
	}
	return b.String()
}

// ssoTitle: รหัสคำนำหน้าของสำนักงานประกันสังคม (003 นาย / 004 นางสาว / 005 นาง)
func ssoTitle(t string) string {
	switch strings.TrimSpace(t) {
	case "นาย":
		return "003"
	case "นางสาว", "น.ส.":
		return "004"
	case "นาง":
		return "005"
	}
	return "   "
}

// fixed: ตัด / เติมช่องว่างด้านขวาให้ยาว n ตัวอักษร (TIS-620 = 1 byte ต่ออักษร)
func fixed(s string, n int) string {
	r := []rune(clean(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r) + strings.Repeat(" ", n-len(r))
}

// amount: จำนวนเงินเป็นสตางค์ ไม่มีจุด เติม 0 ด้านซ้ายยาว n หลัก
func amount(v decimal.Decimal, n int) string {
	return zeros(v.Mul(decimal.NewFromInt(100)).Round(0).String(), n)
}

func zeros(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return strings.Repeat("0", n-len(s)) + s
}

// SSOExportText: สปส.1-10 ส่วนที่ 2 แบบข้อความความยาวคงที่ (record 1 = หัว, record 2 = ผู้ประกันตน) เข้ารหัส TIS-620, CRLF
//
//	1: "1" + เลขที่บัญชีนายจ้าง(10) + ลำดับสาขา(6) + วันที่จ่าย ววดดปป พ.ศ.(6) + งวด ดดปป พ.ศ.(4) + ชื่อสถานประกอบการ(45)
//	   + อัตรา % ×100 (4) + จำนวนผู้ประกันตน(6) + ค่าจ้างรวม(15) + เงินสมทบรวม(14) + ลูกจ้าง(12) + นายจ้าง(12)
//	2: "2" + เลขประจำตัวประชาชน(13) + คำนำหน้า(3) + ชื่อ(30) + นามสกุล(35) + ค่าจ้าง(14) + เงินสมทบ(12) + ว่าง(27)
func SSOExportText(f dto.SSOReport, paid time.Time) ([]byte, error) {
	var b strings.Builder
	be := func(t time.Time) int { return (t.Year() + 543) % 100 }
	fmt.Fprintf(&b, "1%s%s%02d%02d%02d%02d%02d%s%s%06d%s%s%s%s\r\n", fixed(f.AccountNo, 10), fixed(f.BranchNo, 6),
		paid.Day(), int(paid.Month()), be(paid), int(f.Month.Month()), be(f.Month), fixed("", 45),
		zeros(f.Rate.Mul(decimal.NewFromInt(100)).Round(0).String(), 4), len(f.Rows), amount(f.Wage, 15), amount(f.Employee.Add(f.Employer), 14),
		amount(f.Employee, 12), amount(f.Employer, 12))
	for _, x := range f.Rows {
		fmt.Fprintf(&b, "2%s%s%s%s%s%s%s\r\n", fixed(x.NationalID, 13), ssoTitle(x.Title), fixed(x.FirstName, 30), fixed(x.LastName, 35),
			amount(x.Wage, 14), amount(x.Employee5, 12), strings.Repeat(" ", 27))
	}
	return charmap.Windows874.NewEncoder().Bytes([]byte(b.String()))
}

func list[A any, B any](in []A, fn func(A) B) []B {
	out := make([]B, len(in))
	for i, x := range in {
		out[i] = fn(x)
	}
	return out
}
