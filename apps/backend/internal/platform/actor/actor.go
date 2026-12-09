// Package actor คือผู้ใช้ที่ทำรายการของ request — identity ใส่ให้ทุก request ที่ผ่าน Authenticate
// database ใช้ตั้ง apexis.user_id ของ transaction ให้ trigger ของ audit log บันทึกผู้ทำรายการ
package actor

import (
	"context"

	"github.com/google/uuid"
)

type key struct{}

// With ใส่ผู้ใช้ที่ทำรายการลง ctx
func With(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, key{}, userID)
}

// From คืนผู้ใช้ที่ทำรายการใน ctx (ไม่มี = งานของระบบ เช่น ตั้งค่าตอนเริ่มโปรแกรม)
func From(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(key{}).(uuid.UUID)
	return id, ok
}
