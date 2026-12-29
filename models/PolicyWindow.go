package models

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/astaxie/beego/logs"
	"github.com/astaxie/beego/orm"
)

// GroupHash includes the delivery scope. Each inhibition source has its own
// member, so resolving one source does not clear the others.
type PolicyWindow struct {
	Id         int64  `orm:"auto"`
	PolicyID   int64  `orm:"column(policy_id);index"`
	GroupHash  string `orm:"size(64);index"`
	MemberHash string `orm:"size(64)"`
	Expires    int64  `orm:"index"`
}

func (*PolicyWindow) TableUnique() [][]string {
	return [][]string{{"PolicyID", "GroupHash", "MemberHash"}}
}

func ClearPolicyWindows(o orm.Ormer, id int64) error {
	_, err := o.Raw("DELETE FROM policy_window WHERE policy_id = ?", id).Exec()
	return err
}

func CleanPolicyWindows() {
	if _, err := orm.NewOrm().Raw("DELETE FROM policy_window WHERE expires <= ?", time.Now().UnixNano()).Exec(); err != nil {
		logs.Error("clean policy windows:", err)
	}
}

// Lock in ascending rule order before reading any windows. SQLite takes a
// write lock on the first UPDATE and does not support SELECT FOR UPDATE.
func LockPolicy(o orm.Ormer, id int64) (AlertPolicy, error) {
	p := AlertPolicy{Id: id}
	if o.Driver().Type() == orm.DRSqlite {
		if _, err := o.Raw("UPDATE alert_policy SET minutes=minutes WHERE id=?", id).Exec(); err != nil {
			return p, err
		}
		err := o.Read(&p)
		return p, err
	}
	err := o.ReadForUpdate(&p)
	return p, err
}

func windowHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func WindowActive(o orm.Ormer, id int64, group string, now time.Time) (bool, error) {
	n, err := o.QueryTable(new(PolicyWindow)).Filter("PolicyID", id).Filter("GroupHash", windowHash([]byte(group))).Filter("Expires__gt", now.UnixNano()).Count()
	return n > 0, err
}

// The policy row lock serializes decisions for a rule. Upsert directly:
// UPDATE on a missing key followed by INSERT can deadlock on InnoDB gap
// locks even when concurrent requests are working on different policies.
func SetWindow(o orm.Ormer, id int64, group string, member []byte, end time.Time) error {
	groupHash, memberHash := windowHash([]byte(group)), windowHash(member)
	if end.IsZero() {
		_, err := o.QueryTable(new(PolicyWindow)).Filter("PolicyID", id).Filter("GroupHash", groupHash).Filter("MemberHash", memberHash).Delete()
		return err
	}
	query := `INSERT INTO policy_window (policy_id, group_hash, member_hash, expires) VALUES (?, ?, ?, ?)`
	if o.Driver().Type() == orm.DRMySQL {
		query += ` ON DUPLICATE KEY UPDATE expires = GREATEST(expires, ?)`
	} else {
		query += ` ON CONFLICT (policy_id, group_hash, member_hash) DO UPDATE
 SET expires = excluded.expires WHERE policy_window.expires < ?`
	}
	_, err := o.Raw(query, id, groupHash, memberHash, end.UnixNano(), end.UnixNano()).Exec()
	return err
}
