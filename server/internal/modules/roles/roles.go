// Package roles enthält die Vorlagenrollen je Aufgabe. Sie entstehen mit einem
// neuen Mandanten und gehören danach ihm: Vorhandene Rollen bleiben unverändert.
package roles

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
)

// Template ist eine Vorlagenrolle; Codes dürfen auch noch nicht registrierte Transaktionen nennen.
type Template struct {
	Name, Description string
	Codes             []string
}

var accounting = []string{"FB50", "FBL3N", "FC10", "MIRO", "F-28", "F-53", "FBL5N", "FBL1N", "F150", "FF_5", "BP", "ME23N", "VA03", "MB51", "ZKASSE"}

var warehouse = []string{"MIGO", "VL01N", "MMBE", "MB51", "MM03", "ME23N", "VA03", "ZRET", "ZSCAN", "ZLABEL"}

// Templates in der Reihenfolge der Anlage. Rechte auf Benutzer, Rollen und
// Mandanten (SU01, Verwaltung) enthält bewusst keine davon.
var Templates = []Template{
	{"PURCHASING", "Einkauf: Bestellungen und Material pflegen", []string{"ME21N", "ME22N", "ME23N", "MM01", "MM02", "MM03", "MMBE", "MB51",
		"ME11", "ME13", "ZLABEL"}},
	{"SALES", "Verkauf: Aufträge und Fakturen", []string{"VA01", "VA02", "VA03", "VF01", "MM03", "MMBE",
		"VK11", "VK13"}},
	{"WAREHOUSE", "Lager: Wareneingang, Warenausgang und Bestand", warehouse},
	{"WAREHOUSE_LEAD", "Lagerleitung: zusätzlich Buchungen ohne Auftrag", append(slices.Clone(warehouse), "MB1A", "MB1C")},
	{"ACCOUNTING", "Buchhaltung: Belege, Rechnungen und Zahlungen", accounting},
	{"ACCOUNTING_LEAD", "Buchhaltungsleitung: zusätzlich Perioden und Jahresabschluss", append(slices.Clone(accounting), "OB52", "FAGLGVTR",
		"OBY6", "FTXP", "ZDATEV", "ZGOBD", "FOTV", "ZIMPORT")},
	{"DISPLAY", "Nur Anzeige: Belege, Bestände und Salden ansehen", []string{"ME23N", "MM03", "VA03", "MMBE", "MB51", "FBL3N", "FC10", "FBL5N", "FBL1N",
		"ME13", "VK13", "CS03", "CO03"}},
	{"PRODUCTION", "Fertigung: Stücklisten, Aufträge und Rückmeldungen", []string{"CS01", "CS02", "CS03", "CO01", "CO02", "CO03", "CO11N", "MM03", "MMBE", "MB51"}},
}

// Description liefert die mitgelieferte Beschreibung einer Vorlagenrolle, sonst leer.
func Description(name string) string {
	for _, t := range Templates {
		if t.Name == name {
			return t.Description
		}
	}
	return ""
}

// Ensure legt fehlende Vorlagenrollen im Mandanten an, mit execute auf die
// registrierten Codes. tx muss im Kontext dieses Mandanten laufen.
func Ensure(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, actor string, registered []string) error {
	for _, t := range Templates {
		var role uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO role (tenant_id, name, description, created_by, changed_by) VALUES ($1,$2,$3,$4,$4)
			ON CONFLICT (tenant_id, name) DO NOTHING RETURNING id`, tenant, t.Name, t.Description, actor).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("rolle %s: %w", t.Name, err)
		}
		granted := []string{}
		for _, code := range t.Codes {
			if !slices.Contains(registered, code) {
				continue
			}
			var object, activity uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO perm_object (tenant_id, obj_type, obj_name) VALUES ($1,'transaction',$2)
				ON CONFLICT (tenant_id, obj_type, obj_name) DO UPDATE SET obj_name = EXCLUDED.obj_name RETURNING id`, tenant, code).Scan(&object); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `INSERT INTO perm_activity (object_id, activity) VALUES ($1,'execute')
				ON CONFLICT (object_id, activity) DO UPDATE SET activity = EXCLUDED.activity RETURNING id`, object).Scan(&activity); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id) VALUES ($1,$2,$3,$4)`,
				tenant, role, object, activity); err != nil {
				return err
			}
			granted = append(granted, code)
		}
		if err := audit.Append(ctx, tx, audit.Entry{TenantID: tenant, Actor: actor, Action: "create", ObjType: "role", ObjID: role.String(),
			NewValue: map[string]any{"name": t.Name, "transactions": granted}}); err != nil {
			return err
		}
	}
	return nil
}
