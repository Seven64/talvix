-- Demo-Seed (NUR Dev): Rollen CASE_WORKER/VIEWER, Berechtigungen, Beispiel-Dictionary, SoD-Beispiel.
-- Idempotent (ON CONFLICT), Voraussetzung: Mandant 'DEMO' existiert (server bootstrap).
-- Anwenden: psql -f server/scripts/seed-demo.sql  (siehe server/scripts/seed-demo.ps1)

BEGIN;

DO $$
DECLARE
    demo_tenant_id uuid;
    case_role_id uuid;
    viewer_role_id uuid;
    obj_id uuid;
    act_id uuid;
BEGIN
    SELECT id INTO demo_tenant_id FROM tenant WHERE name = 'DEMO';
    IF demo_tenant_id IS NULL THEN
        RAISE EXCEPTION 'DEMO tenant not found — erst `server bootstrap` ausführen';
    END IF;
    PERFORM set_config('app.tenant_id', demo_tenant_id::text, false);

    -- Rollen
    INSERT INTO role (tenant_id, name, description)
    VALUES (demo_tenant_id, 'CASE_WORKER', 'Demo: Sachbearbeiter (Transaktionen + Listen lesen)')
    ON CONFLICT (tenant_id, name) DO UPDATE SET description = EXCLUDED.description
    RETURNING id INTO case_role_id;
    IF case_role_id IS NULL THEN
        SELECT id INTO case_role_id FROM role WHERE tenant_id = demo_tenant_id AND name = 'CASE_WORKER';
    END IF;

    INSERT INTO role (tenant_id, name, description)
    VALUES (demo_tenant_id, 'VIEWER', 'Demo: Nur Listen anzeigen')
    ON CONFLICT (tenant_id, name) DO UPDATE SET description = EXCLUDED.description
    RETURNING id INTO viewer_role_id;
    IF viewer_role_id IS NULL THEN
        SELECT id INTO viewer_role_id FROM role WHERE tenant_id = demo_tenant_id AND name = 'VIEWER';
    END IF;

    -- Berechtigungsobjekte (idempotent)
    INSERT INTO perm_object (tenant_id, obj_type, obj_name) VALUES
        (demo_tenant_id, 'transaction', 'MM.PUR.001'),
        (demo_tenant_id, 'transaction', 'MM.MAT.001'),
        (demo_tenant_id, 'transaction', 'ME21N'),
        (demo_tenant_id, 'transaction', 'ME22N'),
        (demo_tenant_id, 'transaction', 'ME23N'),
        (demo_tenant_id, 'transaction', 'VA01'),
        (demo_tenant_id, 'transaction', 'VA02'),
        (demo_tenant_id, 'transaction', 'VA03'),
        (demo_tenant_id, 'transaction', 'MM01'),
        (demo_tenant_id, 'transaction', 'MM02'),
        (demo_tenant_id, 'transaction', 'MM03'),
        (demo_tenant_id, 'transaction', 'SU01'),
        (demo_tenant_id, 'transaction', 'FB50'),
        (demo_tenant_id, 'transaction', 'FBL3N'),
        (demo_tenant_id, 'transaction', 'MIGO'),
        (demo_tenant_id, 'transaction', 'MIRO'),
        (demo_tenant_id, 'transaction', 'BP'),
        (demo_tenant_id, 'transaction', 'FBL5N'),
        (demo_tenant_id, 'transaction', 'FBL1N'),
        (demo_tenant_id, 'transaction', 'F-28'),
        (demo_tenant_id, 'transaction', 'F-53'),
        (demo_tenant_id, 'transaction', 'F150'),
        (demo_tenant_id, 'transaction', 'FF_5'),
        (demo_tenant_id, 'transaction', 'OB52'),
        (demo_tenant_id, 'transaction', 'FC10'),
        (demo_tenant_id, 'transaction', 'FAGLGVTR'),
        (demo_tenant_id, 'transaction', 'VL01N'),
        (demo_tenant_id, 'transaction', 'VF01'),
        (demo_tenant_id, 'transaction', 'MMBE'),
        (demo_tenant_id, 'transaction', 'MB51'),
        (demo_tenant_id, 'list', 'EKPO'),
        (demo_tenant_id, 'list', 'MARA'),
        (demo_tenant_id, 'screen', '*')
    ON CONFLICT (tenant_id, obj_type, obj_name) DO NOTHING;

    -- Aktivitäten je Objekttyp
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'execute' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'transaction'
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'display' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type IN ('list', 'screen')
    ON CONFLICT (object_id, activity) DO NOTHING;

    -- CASE_WORKER: MM.PUR.001/MM.MAT.001 ausführen, EKPO/MARA anzeigen, Screens anzeigen
    INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id)
    SELECT demo_tenant_id, case_role_id, po.id, pa.id
    FROM perm_object po JOIN perm_activity pa ON pa.object_id = po.id
    WHERE po.tenant_id = demo_tenant_id
      AND (
        (po.obj_type = 'transaction' AND pa.activity = 'execute' AND po.obj_name NOT IN ('OB52', 'FAGLGVTR'))
        OR (po.obj_type = 'screen' AND pa.activity = 'display')
        OR (po.obj_type = 'list' AND po.obj_name IN ('EKPO', 'MARA') AND pa.activity = 'display')
      )
    ON CONFLICT (tenant_id, role_id, object_id, activity_id) DO NOTHING;

    -- VIEWER: nur EKPO/MARA anzeigen
    INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id)
    SELECT demo_tenant_id, viewer_role_id, po.id, pa.id
    FROM perm_object po JOIN perm_activity pa ON pa.object_id = po.id
    WHERE po.tenant_id = demo_tenant_id
      AND po.obj_type = 'list' AND po.obj_name IN ('EKPO', 'MARA') AND pa.activity = 'display'
    ON CONFLICT (tenant_id, role_id, object_id, activity_id) DO NOTHING;

    -- Beispiel-Dictionary (Demo-Domäne/-Element/-Tabelle/-Feld)
    INSERT INTO dd_domain (tenant_id, name, datatype, length)
    VALUES (demo_tenant_id, 'ZDEMO_STATUS', 'CHAR', 1)
    ON CONFLICT (tenant_id, name) DO NOTHING;
    INSERT INTO dd_element (tenant_id, name, domain_id)
    SELECT demo_tenant_id, 'ZDEMO_STATUS_TXT', id FROM dd_domain
    WHERE tenant_id = demo_tenant_id AND name = 'ZDEMO_STATUS'
    ON CONFLICT (tenant_id, name) DO NOTHING;
    INSERT INTO dd_table (tenant_id, name, is_system)
    VALUES (demo_tenant_id, 'ZDEMO_HEAD', false)
    ON CONFLICT (tenant_id, name) DO NOTHING;
    INSERT INTO dd_field (table_id, element_id, name, position, is_key)
    SELECT t.id, e.id, 'STATUS', 1, false
    FROM dd_table t JOIN dd_element e ON e.name = 'ZDEMO_STATUS_TXT'
    WHERE t.tenant_id = demo_tenant_id AND t.name = 'ZDEMO_HEAD'
    ON CONFLICT (table_id, name) DO NOTHING;

    -- SoD-Beispiel: FULL_ACCESS und CASE_WORKER nicht gleichzeitig (Demo)
    INSERT INTO sod_rule (tenant_id, name, role_a_id, role_b_id)
    SELECT demo_tenant_id, 'DEMO_FULL_VS_CASE',
           (SELECT id FROM role WHERE tenant_id = demo_tenant_id AND name = 'FULL_ACCESS'),
           case_role_id
    WHERE EXISTS (SELECT 1 FROM role WHERE tenant_id = demo_tenant_id AND name = 'FULL_ACCESS')
    ON CONFLICT (tenant_id, name) DO NOTHING;

    -- Beispiel-Text (Lokalisierung)
    INSERT INTO txt (tenant_id, lang, obj_type, obj_key, text)
    VALUES (demo_tenant_id, 'DE', 'transaction', 'MM.PUR.001', 'Demo: Bestellung pflegen')
    ON CONFLICT (tenant_id, lang, obj_type, obj_key) DO NOTHING;
END $$;

COMMIT;
