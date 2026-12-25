package txn

import "github.com/talvix/server/internal/audit"

// AuditEntry ist ein Eintrag für AuditAll.
type AuditEntry struct {
	Action, Type, ID string
	Old, New         any
}

// AuditAll schreibt viele Einträge auf einmal, sonst wie Audit.
func (c *Ctx) AuditAll(list []AuditEntry) error {
	out := make([]audit.Entry, len(list))
	for i, e := range list {
		out[i] = audit.Entry{TenantID: c.TenantID, Actor: c.UserID.String(), Action: e.Action, ObjType: e.Type, ObjID: e.ID, OldValue: e.Old, NewValue: e.New}
	}
	return audit.AppendAll(c, c.Tx, out)
}

// CheckField prüft einen Wert, der nicht aus einer Maske kommt, wie eine Eingabe in f.
func CheckField(f Field, v string) error {
	if err := validValue(f.Label, v, f.Type, f.Length, f.Decimals); err != nil {
		return FieldErrorf(f.Name, "%s", err)
	}
	return nil
}
