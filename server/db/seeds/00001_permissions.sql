-- +goose Up
-- 00001_permissions.sql — Seed permissions for demo tenant
-- Permission objects, activities, and FULL_ACCESS role with full permissions
-- Hinweis: Diese Datei liegt bewusst NICHT in db/migrations (kein goose-Autostart).
-- Manuell anwenden (Demo): psql "$TALVIX_DB_DSN" -f db/seeds/00001_permissions.sql
-- Voraussetzung: Mandant 'DEMO' existiert (z. B. via `server bootstrap`).
-- Für die Menüeinträge nicht mehr nötig: `server bootstrap` vergibt deren Rechte selbst.

-- First, get the DEMO tenant ID
DO $$
DECLARE
    demo_tenant_id uuid;
    full_access_role_id uuid;
    txn_obj_id uuid;
    list_obj_id uuid;
    screen_obj_id uuid;
    user_obj_id uuid;
    admin_obj_id uuid;
BEGIN
    -- Get DEMO tenant ID
    SELECT id INTO demo_tenant_id FROM tenant WHERE name = 'DEMO';
    IF demo_tenant_id IS NULL THEN
        RAISE EXCEPTION 'DEMO tenant not found';
    END IF;

    -- Mandanten-Kontext für FORCE-RLS-Policies setzen (Migration 00003)
    PERFORM set_config('app.tenant_id', demo_tenant_id::text, false);

    -- Create or get FULL_ACCESS role
    INSERT INTO role (tenant_id, name, description)
    VALUES (demo_tenant_id, 'FULL_ACCESS', 'Voller Zugriff (Bootstrap)')
    ON CONFLICT (tenant_id, name) DO UPDATE SET description = EXCLUDED.description
    RETURNING id INTO full_access_role_id;

    -- If role existed, get its ID
    IF full_access_role_id IS NULL THEN
        SELECT id INTO full_access_role_id FROM role WHERE tenant_id = demo_tenant_id AND name = 'FULL_ACCESS';
    END IF;

    -- Permission objects for transactions
    INSERT INTO perm_object (tenant_id, obj_type, obj_name)
    VALUES 
        (demo_tenant_id, 'transaction', 'MM.PUR.001'),
        (demo_tenant_id, 'transaction', 'MM.PUR.002'),
        (demo_tenant_id, 'transaction', 'SD.SAL.001'),
        (demo_tenant_id, 'transaction', 'MM.MAT.001'),
        (demo_tenant_id, 'transaction', 'SU.ADM.001'),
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
        (demo_tenant_id, 'transaction', 'MIGO'),
        (demo_tenant_id, 'transaction', 'MIRO'),
        (demo_tenant_id, 'transaction', 'VL01N'),
        (demo_tenant_id, 'transaction', 'VF01'),
        (demo_tenant_id, 'transaction', 'MMBE'),
        (demo_tenant_id, 'transaction', 'MB51'),
        (demo_tenant_id, 'list', 'EKPO'),
        (demo_tenant_id, 'list', 'EKKO'),
        (demo_tenant_id, 'list', 'VBAP'),
        (demo_tenant_id, 'list', 'VBPA'),
        (demo_tenant_id, 'list', 'MARA'),
        (demo_tenant_id, 'list', 'USR02'),
        (demo_tenant_id, 'screen', '*'),
        (demo_tenant_id, 'user', '*'),
        (demo_tenant_id, 'admin', '*'),
        (demo_tenant_id, 'tenant', '*'),
        (demo_tenant_id, 'role', '*'),
        (demo_tenant_id, 'session', '*'),
        (demo_tenant_id, 'audit', '*'),
        (demo_tenant_id, 'message', '*'),
        (demo_tenant_id, 'apikey', '*'),
        (demo_tenant_id, 'webhook', '*'),
        (demo_tenant_id, 'connector', '*')
    ON CONFLICT (tenant_id, obj_type, obj_name) DO NOTHING;

    -- Permission activities
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'execute' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'transaction'
    ON CONFLICT (object_id, activity) DO NOTHING;

    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'display' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'list'
    ON CONFLICT (object_id, activity) DO NOTHING;

    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'change' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'list'
    ON CONFLICT (object_id, activity) DO NOTHING;

    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'display' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'screen'
    ON CONFLICT (object_id, activity) DO NOTHING;

    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'create' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'user'
    ON CONFLICT (object_id, activity) DO NOTHING;

    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'lock' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'user'
    ON CONFLICT (object_id, activity) DO NOTHING;

    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'display' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'admin'
    ON CONFLICT (object_id, activity) DO NOTHING;

    -- Verwaltung Teil 2: Mandanten, Rollen, Sitzungen, Audit, Meldungen, Keys, Webhooks, Connectoren
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'display' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'user'
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, a FROM perm_object po
    CROSS JOIN (VALUES ('create'), ('display')) AS acts(a)
    WHERE po.tenant_id = demo_tenant_id AND po.obj_type IN ('tenant', 'message')
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, a FROM perm_object po
    CROSS JOIN (VALUES ('create'), ('display'), ('change')) AS acts(a)
    WHERE po.tenant_id = demo_tenant_id AND po.obj_type = 'role'
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, a FROM perm_object po
    CROSS JOIN (VALUES ('display'), ('delete')) AS acts(a)
    WHERE po.tenant_id = demo_tenant_id AND po.obj_type IN ('session', 'apikey')
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, a FROM perm_object po
    CROSS JOIN (VALUES ('create'), ('display'), ('delete')) AS acts(a)
    WHERE po.tenant_id = demo_tenant_id AND po.obj_type IN ('apikey', 'webhook')
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, 'display' FROM perm_object WHERE tenant_id = demo_tenant_id AND obj_type = 'audit'
    ON CONFLICT (object_id, activity) DO NOTHING;
    INSERT INTO perm_activity (object_id, activity)
    SELECT id, a FROM perm_object po
    CROSS JOIN (VALUES ('create'), ('display'), ('update'), ('delete'), ('test'), ('run')) AS acts(a)
    WHERE po.tenant_id = demo_tenant_id AND po.obj_type = 'connector'
    ON CONFLICT (object_id, activity) DO NOTHING;

    -- Assign all permissions to FULL_ACCESS role
    INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id)
    SELECT
        demo_tenant_id,
        full_access_role_id,
        po.id,
        pa.id
    FROM perm_object po
    JOIN perm_activity pa ON pa.object_id = po.id
    WHERE po.tenant_id = demo_tenant_id
    ON CONFLICT (tenant_id, role_id, object_id, activity_id) DO NOTHING;

END $$;

-- +goose Down
-- No down migration for seeds (data only)