-- Recognize the six migrations that could have been installed before tracking was added.
CREATE TEMP TABLE legacy_migrations AS
WITH checks (version, present) AS (
    SELECT 1, to_regclass('public.' || name) IS NOT NULL
    FROM unnest(ARRAY['businesses','users','platform_admins','business_memberships','customers',
        'services','visits','visit_services','face_embeddings','visits_business_date_idx',
        'visits_business_customer_date_idx','face_embeddings_business_customer_idx']) AS t(name)
    UNION ALL SELECT 2, to_regclass('public.' || name) IS NOT NULL
    FROM unnest(ARRAY['join_requests','join_requests_one_pending_per_user_idx','join_requests_business_status_idx']) AS t(name)
    UNION ALL SELECT 3, to_regclass('public.' || name) IS NOT NULL
    FROM unnest(ARRAY['business_invitations','business_invitations_business_idx']) AS t(name)
    UNION ALL SELECT 4, to_regclass('public.' || name) IS NOT NULL
    FROM unnest(ARRAY['service_sessions','service_sessions_pending_idx']) AS t(name)
    UNION ALL SELECT v.version, EXISTS (
        SELECT 1 FROM information_schema.columns c WHERE c.table_schema = 'public'
            AND c.table_name = v.table_name AND c.column_name = v.column_name
    )
    FROM (VALUES
        (5,'visits','cancelled_at'), (5,'customers','deleted_at'), (5,'business_memberships','removed_at'),
        (5,'users','deleted_at'), (5,'users','token_version'), (5,'users','recovery_code_hash'),
        (6,'users','reset_code_expires_at'), (6,'users','reset_last_requested_at'),
        (6,'users','reset_hour_started_at'), (6,'users','reset_hour_count')
    ) AS v(version,table_name,column_name)
    UNION ALL SELECT 5, EXISTS (SELECT 1 FROM pg_constraint
        WHERE conname = 'users_active_credentials_check' AND conrelid = to_regclass('public.users'))
    UNION ALL SELECT 6, to_regclass('public.password_reset_mail_quota') IS NOT NULL
)
SELECT version, bool_and(present) AS complete, bool_or(present) AS any_present
FROM checks GROUP BY version;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM legacy_migrations WHERE any_present AND NOT complete)
        OR EXISTS (SELECT 1 FROM legacy_migrations earlier JOIN legacy_migrations later
            ON earlier.version < later.version WHERE NOT earlier.complete AND later.complete)
    THEN
        RAISE EXCEPTION 'Mevcut şema migration sırasıyla uyuşmuyor. Kayıtlar korunarak işlem durduruldu.';
    END IF;
END
$$;
