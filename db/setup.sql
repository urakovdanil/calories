-- One-time setup for the calorie tracker in the Supabase project it shares
-- with tg_scraper_web and the real-estate dashboard. Run it in Dashboard →
-- SQL Editor as the default `postgres` user, after replacing the password.
-- The app then connects as calorie_app, which can touch nothing but schema
-- calorie. It has no rights on schemas tgweb or realestate, and their roles
-- have none here.
--
-- Password: a long random hex string (nothing that needs URL encoding), e.g.
-- `openssl rand -hex 24` in your own terminal. It goes only here and in
-- DATABASE_URL (.env.local and Render's dashboard), never in git.
-- Connection URL (Session pooler, port 5432):
--   postgresql://calorie_app.<project-ref>:<password>@aws-….pooler.supabase.com:5432/postgres

create role calorie_app with login noinherit nocreatedb nocreaterole
  connection limit 8  -- two instances during a deploy (3 each, postgres.maxConns) + cmd/import or psql
  password 'REPLACE_WITH_RANDOM_HEX_PASSWORD';

-- needed so `postgres` may create a schema owned by calorie_app
grant calorie_app to postgres;

-- The app's own schema. Keep it OUT of the Data API's exposed schemas
-- (Settings → Data API → Exposed schemas).
create schema calorie authorization calorie_app;
revoke all on schema calorie from public;
revoke all on schema calorie from anon, authenticated;
alter default privileges for role calorie_app in schema calorie revoke all on tables    from public, anon, authenticated;
alter default privileges for role calorie_app in schema calorie revoke all on sequences from public, anon, authenticated;
alter default privileges for role calorie_app in schema calorie revoke all on functions from public, anon, authenticated;

-- Session defaults: its own schema only, and no runaway queries.
alter role calorie_app set search_path = calorie;
alter role calorie_app set statement_timeout = '5s';
alter role calorie_app set lock_timeout = '3s';
alter role calorie_app set idle_in_transaction_session_timeout = '30s';

-- Check 1: expect  calorie | calorie_app | false | false
select n.nspname, pg_get_userbyid(n.nspowner),
       has_schema_privilege('anon', 'calorie', 'usage')          as anon_usage,
       has_schema_privilege('authenticated', 'calorie', 'usage') as authenticated_usage
from pg_namespace n where n.nspname = 'calorie';

-- Check 2: no app role may use another app's schema. Expect every
-- cross_usage to be false (rows for roles or schemas that don't exist are skipped).
select r.rolname as role, s.nspname as schema,
       has_schema_privilege(r.rolname, s.nspname, 'usage') as cross_usage
from pg_roles r
cross join pg_namespace s
where r.rolname in ('calorie_app', 'realestate_app', 'tgweb_app')
  and s.nspname in ('calorie', 'realestate', 'tgweb')
  and s.nspname <> case r.rolname
                     when 'calorie_app' then 'calorie'
                     when 'realestate_app' then 'realestate'
                     when 'tgweb_app' then 'tgweb'
                   end
order by 1, 2;
