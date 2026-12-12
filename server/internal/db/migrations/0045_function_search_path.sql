-- 0045: pin search_path on the Bible trigger functions.
--
-- Supabase's security advisor flags these five functions (from 0023) with
-- "function_search_path_mutable": they resolve table names through the
-- caller's search_path, so a role that can create objects earlier on that path
-- could shadow a table the trigger writes to.
--
-- SET search_path FROM CURRENT stores the search_path in effect while this
-- migration runs, which is the schema the app's tables live in: `public` on a
-- plain database, `iconfess` on Supabase (the role's search_path, and the
-- runner's SET LOCAL in make migrate-sql). A fixed literal would be wrong for
-- one of the two. Behaviour is unchanged: the functions already ran with that
-- path.
ALTER FUNCTION bible_index_inserted_verses() SET search_path FROM CURRENT;
ALTER FUNCTION bible_refresh_search_rights() SET search_path FROM CURRENT;
ALTER FUNCTION bible_revoke_offline_on_rights_change() SET search_path FROM CURRENT;
ALTER FUNCTION bible_prevent_verse_change() SET search_path FROM CURRENT;
ALTER FUNCTION bible_prevent_source_replacement() SET search_path FROM CURRENT;
