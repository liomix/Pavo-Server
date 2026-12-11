-- Pavo 数据库的完整 schema：database/migrations 全部应用后的状态快照。
--
-- 用途一：新环境没有二进制时手工建库
--   psql -h 127.0.0.1 -U Pavo -d pavo -f database/pavo.sql
-- 用途二：快速看清当前有哪些表、索引和约束，不必逐个翻迁移文件。
--
-- 文件末尾把 22 个迁移记成了「已应用」，所以服务启动时不会重跑它们；
-- 之后的结构变更仍然只改 database/migrations 里的新文件，改完再重新导出本文件。
--
-- 重新生成：
--   pg_dump --schema-only --no-owner --no-privileges --no-tablespaces \
--     -h 127.0.0.1 -U Pavo -d pavo > /tmp/pavo.schema.sql
--   去掉 \restrict / \unrestrict 两行，再补回本文件的头部与末尾记录。

--
-- PostgreSQL database dump
--


-- Dumped from database version 17.12
-- Dumped by pg_dump version 17.12

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_table_access_method = heap;

--
-- Name: admin_accounts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.admin_accounts (
    id text NOT NULL,
    username text NOT NULL,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    last_login_at timestamp with time zone,
    password_is_initial boolean DEFAULT true NOT NULL,
    initial_password text,
    CONSTRAINT admin_accounts_display_name_length CHECK (((char_length(btrim(display_name)) >= 1) AND (char_length(btrim(display_name)) <= 80))),
    CONSTRAINT admin_accounts_password_hash_shape CHECK ((password_hash ~ '^pbkdf2-sha256\$[0-9]{1,8}\$[A-Za-z0-9+/]{8,64}\$[A-Za-z0-9+/]{16,128}$'::text)),
    CONSTRAINT admin_accounts_status_valid CHECK ((status = ANY (ARRAY['active'::text, 'disabled'::text]))),
    CONSTRAINT admin_accounts_username_shape CHECK ((username ~ '^[a-z0-9][a-z0-9._-]{2,39}$'::text))
);


--
-- Name: TABLE admin_accounts; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.admin_accounts IS 'Operator identities. Single role on purpose: every account may moderate comments and manage accounts, and the last active one cannot be disabled or deleted.';


--
-- Name: COLUMN admin_accounts.password_hash; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.admin_accounts.password_hash IS 'PBKDF2-HMAC-SHA256 digest encoded as scheme$cost$salt$key, so the cost can be raised without a migration.';


--
-- Name: COLUMN admin_accounts.last_login_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.admin_accounts.last_login_at IS 'NULL means the account has never signed in; that is different from an account created long ago and used immediately.';


--
-- Name: COLUMN admin_accounts.password_is_initial; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.admin_accounts.password_is_initial IS 'True until the account changes its own password. An administrator resetting someone else''s password sets it back to true, because the target still has to choose their own.';


--
-- Name: COLUMN admin_accounts.initial_password; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.admin_accounts.initial_password IS 'Plaintext of the initial password, shown on the development console login page until the account changes it. NULL everywhere else; never returned by the JSON API.';


--
-- Name: admin_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.admin_sessions (
    id text NOT NULL,
    account_id text NOT NULL,
    token_hash text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    ip text DEFAULT ''::text NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    CONSTRAINT admin_sessions_expiry_after_created CHECK ((expires_at > created_at)),
    CONSTRAINT admin_sessions_ip_length CHECK ((char_length(ip) <= 64)),
    CONSTRAINT admin_sessions_token_hash_shape CHECK ((token_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT admin_sessions_user_agent_length CHECK ((char_length(user_agent) <= 512))
);


--
-- Name: TABLE admin_sessions; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.admin_sessions IS 'Sign-in sessions. Only the SHA-256 digest of the bearer token is stored, so a database dump cannot be replayed.';


--
-- Name: COLUMN admin_sessions.expires_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.admin_sessions.expires_at IS 'Absolute expiry, not sliding: an active attacker must not be able to keep a stolen token alive forever.';


--
-- Name: COLUMN admin_sessions.revoked_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.admin_sessions.revoked_at IS 'Set on sign-out. Rows are kept until they expire so the audit trail can still name the session that performed an action.';


--
-- Name: admin_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.admin_settings (
    key text NOT NULL,
    value text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id text NOT NULL,
    actor_id text,
    actor_name text DEFAULT ''::text NOT NULL,
    action text NOT NULL,
    resource text NOT NULL,
    resource_id text DEFAULT ''::text NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    ip text DEFAULT ''::text NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    CONSTRAINT audit_logs_action_shape CHECK ((action ~ '^[a-z][a-z0-9]*(\.[a-z0-9_]+)+$'::text)),
    CONSTRAINT audit_logs_resource_shape CHECK ((resource ~ '^[a-z][a-z0-9_]*$'::text))
);


--
-- Name: TABLE audit_logs; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.audit_logs IS 'Append-only record of privileged actions. actor_id is not a foreign key so the trail outlives the account it names.';


--
-- Name: COLUMN audit_logs.actor_name; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.audit_logs.actor_name IS 'Username at the time of the action, snapshotted so the row stays readable after a rename or deletion.';


--
-- Name: COLUMN audit_logs.action; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.audit_logs.action IS 'Dotted, stable action name, e.g. auth.login or comment.moderate. Clients filter on it.';


--
-- Name: comments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.comments (
    id text NOT NULL,
    post_slug text NOT NULL,
    parent_id text,
    author_name text NOT NULL,
    author_email text NOT NULL,
    author_website text DEFAULT ''::text NOT NULL,
    body text NOT NULL,
    status text NOT NULL,
    delete_token_hash text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    author_is_owner boolean DEFAULT false NOT NULL,
    CONSTRAINT comments_author_email_length CHECK ((char_length(author_email) <= 254)),
    CONSTRAINT comments_author_name_length CHECK (((char_length(author_name) >= 1) AND (char_length(author_name) <= 80))),
    CONSTRAINT comments_author_website_length CHECK ((char_length(author_website) <= 200)),
    CONSTRAINT comments_body_length CHECK ((char_length(body) <= 2000)),
    CONSTRAINT comments_body_not_blank CHECK ((btrim(body) <> ''::text)),
    CONSTRAINT comments_delete_token_hash_digest CHECK (((delete_token_hash IS NULL) OR (delete_token_hash ~ '^[0-9a-f]{64}$'::text))),
    CONSTRAINT comments_not_own_parent CHECK (((parent_id IS NULL) OR (parent_id <> id))),
    CONSTRAINT comments_post_slug_length CHECK (((char_length(post_slug) >= 1) AND (char_length(post_slug) <= 200))),
    CONSTRAINT comments_status_valid CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text, 'spam'::text])))
);


--
-- Name: TABLE comments; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.comments IS 'Reader comments. One row per comment; replies point at their parent through parent_id (ON DELETE CASCADE).';


--
-- Name: COLUMN comments.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.comments.id IS 'Random 128-bit identifier, hex encoded, generated by the service. Used as the primary key because it is also the public identifier: the API exposes it, clients store it, and a comment is never looked up by any other key. A surrogate bigint plus a separate public_id would add a column and a join for no gain at this scale.';


--
-- Name: COLUMN comments.body; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.comments.body IS 'Markdown source as the author wrote it (text, line breaks, inline emoji as shortcodes like `:huoying/hy-1:`). Never rendered HTML: rendering is the reader''s job, and a stored <img> would pin this row to one asset path and spend the length budget on markup.';


--
-- Name: COLUMN comments.status; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.comments.status IS 'Moderation state. Only approved rows are publicly readable.';


--
-- Name: COLUMN comments.delete_token_hash; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.comments.delete_token_hash IS 'SHA-256 of the credential handed to the author once, at creation. NULL means the author has no credential (imported rows): only the site owner can delete those. The plaintext is never stored.';


--
-- Name: idempotency_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.idempotency_keys (
    scope text NOT NULL,
    key text NOT NULL,
    request_hash text NOT NULL,
    status_code integer,
    response bytea,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT idempotency_keys_hash_present CHECK ((request_hash <> ''::text)),
    CONSTRAINT idempotency_keys_key_length CHECK (((char_length(key) >= 8) AND (char_length(key) <= 200))),
    CONSTRAINT idempotency_keys_response_paired CHECK (((status_code IS NULL) = (response IS NULL))),
    CONSTRAINT idempotency_keys_scope_present CHECK ((scope <> ''::text)),
    CONSTRAINT idempotency_keys_status_valid CHECK (((status_code IS NULL) OR ((status_code >= 100) AND (status_code <= 599))))
);


--
-- Name: TABLE idempotency_keys; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.idempotency_keys IS 'One row per (scope, key). The row is claimed before the work runs and completed after, so two requests arriving together cannot both execute: the primary key decides.';


--
-- Name: COLUMN idempotency_keys.scope; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.idempotency_keys.scope IS 'Which operation the key belongs to. A key is only unique within one scope: the same client-generated string posted to two endpoints must not collide.';


--
-- Name: COLUMN idempotency_keys.request_hash; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.idempotency_keys.request_hash IS 'Digest of the exact request body. The same key with a different body is a client bug, and it is answered with 409 rather than by replaying an answer to a question nobody asked.';


--
-- Name: COLUMN idempotency_keys.response; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.idempotency_keys.response IS 'The recorded response body, replayed verbatim. Kept as bytea rather than jsonb: jsonb reorders keys and drops duplicates, and a replay must be the same bytes.';


--
-- Name: COLUMN idempotency_keys.created_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.idempotency_keys.created_at IS 'When the key was claimed. Drives the retention sweep; rows past the window are deleted, and the key becomes usable again.';


--
-- Name: mail_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mail_settings (
    id smallint DEFAULT 1 NOT NULL,
    host text DEFAULT ''::text NOT NULL,
    port integer DEFAULT 587 NOT NULL,
    tls text DEFAULT 'auto'::text NOT NULL,
    username text DEFAULT ''::text NOT NULL,
    password text DEFAULT ''::text NOT NULL,
    sender_mail text DEFAULT ''::text NOT NULL,
    sender_name text DEFAULT ''::text NOT NULL,
    admin_mail text DEFAULT ''::text NOT NULL,
    reply_notify boolean DEFAULT true NOT NULL,
    admin_notify boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    template_admin text DEFAULT ''::text NOT NULL,
    template_reply text DEFAULT ''::text NOT NULL,
    owner_key text DEFAULT replace(((gen_random_uuid())::text || (gen_random_uuid())::text), '-'::text, ''::text) NOT NULL,
    CONSTRAINT mail_settings_port_range CHECK (((port >= 1) AND (port <= 65535))),
    CONSTRAINT mail_settings_singleton CHECK ((id = 1)),
    CONSTRAINT mail_settings_tls_mode CHECK ((tls = ANY (ARRAY['auto'::text, 'starttls'::text, 'implicit'::text, 'none'::text])))
);


--
-- Name: TABLE mail_settings; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.mail_settings IS 'Single-row outbound mail configuration, editable from the console.';


--
-- Name: COLUMN mail_settings.admin_mail; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.mail_settings.admin_mail IS 'Comma-separated recipients of the "new comment" notice. Empty disables that notice.';


--
-- Name: COLUMN mail_settings.template_admin; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.mail_settings.template_admin IS 'Full HTML body for the "new comment" notice. Empty uses the built-in template.';


--
-- Name: COLUMN mail_settings.template_reply; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.mail_settings.template_reply IS 'Full HTML body for the "someone replied to you" notice. Empty uses the built-in template.';


--
-- Name: post_likes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.post_likes (
    post_slug text NOT NULL,
    visitor_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT post_likes_slug_length CHECK (((char_length(post_slug) >= 1) AND (char_length(post_slug) <= 200))),
    CONSTRAINT post_likes_visitor_length CHECK (((char_length(visitor_id) >= 8) AND (char_length(visitor_id) <= 128)))
);


--
-- Name: post_views; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.post_views (
    slug text NOT NULL,
    views bigint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT post_views_slug_length CHECK (((char_length(slug) >= 1) AND (char_length(slug) <= 200))),
    CONSTRAINT post_views_views_non_negative CHECK ((views >= 0))
);


--
-- Name: COLUMN post_views.created_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.post_views.created_at IS 'First recorded read. For rows written before this column existed, backfilled from updated_at (an upper bound on the real first read).';


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    name text NOT NULL,
    applied_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: site_counters; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.site_counters (
    id smallint NOT NULL,
    views bigint DEFAULT 0 NOT NULL,
    visitors bigint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_counters_single_row CHECK ((id = 1)),
    CONSTRAINT site_counters_views_non_negative CHECK ((views >= 0)),
    CONSTRAINT site_counters_visitors_non_negative CHECK ((visitors >= 0)),
    CONSTRAINT site_counters_visitors_within_views CHECK ((visitors <= views))
);


--
-- Name: COLUMN site_counters.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.site_counters.id IS 'Singleton sentinel. The CHECK pins it to 1 so no second "the counter" row can appear; smallint is enough for a column that only ever holds that value.';


--
-- Name: site_visitors; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.site_visitors (
    visitor_id text NOT NULL,
    first_seen timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_visitors_id_not_blank CHECK ((visitor_id <> ''::text))
);


--
-- Name: COLUMN site_visitors.first_seen; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.site_visitors.first_seen IS 'When this browser was first counted. Named for what it means rather than created_at: the row exists only to remember that this visitor has been seen.';


--
-- Name: admin_accounts admin_accounts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.admin_accounts
    ADD CONSTRAINT admin_accounts_pkey PRIMARY KEY (id);


--
-- Name: admin_sessions admin_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.admin_sessions
    ADD CONSTRAINT admin_sessions_pkey PRIMARY KEY (id);


--
-- Name: admin_settings admin_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.admin_settings
    ADD CONSTRAINT admin_settings_pkey PRIMARY KEY (key);


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: comments comments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comments
    ADD CONSTRAINT comments_pkey PRIMARY KEY (id);


--
-- Name: idempotency_keys idempotency_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.idempotency_keys
    ADD CONSTRAINT idempotency_keys_pkey PRIMARY KEY (scope, key);


--
-- Name: mail_settings mail_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mail_settings
    ADD CONSTRAINT mail_settings_pkey PRIMARY KEY (id);


--
-- Name: post_likes post_likes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post_likes
    ADD CONSTRAINT post_likes_pkey PRIMARY KEY (post_slug, visitor_id);


--
-- Name: post_views post_views_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post_views
    ADD CONSTRAINT post_views_pkey PRIMARY KEY (slug);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (name);


--
-- Name: site_counters site_counters_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.site_counters
    ADD CONSTRAINT site_counters_pkey PRIMARY KEY (id);


--
-- Name: site_visitors site_visitors_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.site_visitors
    ADD CONSTRAINT site_visitors_pkey PRIMARY KEY (visitor_id);


--
-- Name: admin_accounts_created_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX admin_accounts_created_idx ON public.admin_accounts USING btree (created_at DESC, id DESC);


--
-- Name: admin_accounts_username_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX admin_accounts_username_key ON public.admin_accounts USING btree (username);


--
-- Name: admin_sessions_account_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX admin_sessions_account_idx ON public.admin_sessions USING btree (account_id, created_at DESC, id DESC);


--
-- Name: admin_sessions_expiry_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX admin_sessions_expiry_idx ON public.admin_sessions USING btree (expires_at);


--
-- Name: admin_sessions_token_hash_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX admin_sessions_token_hash_key ON public.admin_sessions USING btree (token_hash);


--
-- Name: audit_logs_action_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX audit_logs_action_idx ON public.audit_logs USING btree (action, created_at DESC, id DESC);


--
-- Name: audit_logs_actor_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX audit_logs_actor_idx ON public.audit_logs USING btree (actor_id, created_at DESC, id DESC);


--
-- Name: audit_logs_created_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX audit_logs_created_idx ON public.audit_logs USING btree (created_at DESC, id DESC);


--
-- Name: comments_parent_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX comments_parent_idx ON public.comments USING btree (parent_id);


--
-- Name: INDEX comments_parent_idx; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON INDEX public.comments_parent_idx IS 'Replies of one comment. Also what keeps ON DELETE CASCADE proportional to one thread instead of the whole table: PostgreSQL never indexes a foreign key on its own.';


--
-- Name: comments_status_created_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX comments_status_created_idx ON public.comments USING btree (status, created_at DESC, id DESC);


--
-- Name: INDEX comments_status_created_idx; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON INDEX public.comments_status_created_idx IS 'Serves the cross-post moderation queue: WHERE status = $1 ORDER BY created_at DESC, id DESC.';


--
-- Name: comments_thread_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX comments_thread_idx ON public.comments USING btree (post_slug, created_at DESC, id DESC);


--
-- Name: INDEX comments_thread_idx; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON INDEX public.comments_thread_idx IS 'Thread listing without a status filter (moderator view, status=all). Not a prefix of comments_thread_status_idx, so it cannot be dropped without turning that query into a sort.';


--
-- Name: comments_thread_status_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX comments_thread_status_idx ON public.comments USING btree (post_slug, status, created_at DESC, id DESC);


--
-- Name: INDEX comments_thread_status_idx; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON INDEX public.comments_thread_status_idx IS 'Public thread listing and batch counts: (post_slug, status, created_at DESC, id DESC) serves the filter, the sort and the keyset cursor in one ordered scan.';


--
-- Name: idempotency_keys_created_at_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idempotency_keys_created_at_idx ON public.idempotency_keys USING btree (created_at);


--
-- Name: admin_sessions admin_sessions_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.admin_sessions
    ADD CONSTRAINT admin_sessions_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.admin_accounts(id) ON DELETE CASCADE;


--
-- Name: comments comments_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comments
    ADD CONSTRAINT comments_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.comments(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--



-- 这份文件是一次性基线：导入它的库里，所有迁移都算已应用。
INSERT INTO public.schema_migrations (name) VALUES
  ('0001_admin.sql'),
  ('0002_admin_password_is_initial.sql'),
  ('0003_admin_initial_password.sql'),
  ('0004_admin_settings.sql'),
  ('0005_comments.sql'),
  ('0006_comment_constraints.sql'),
  ('0007_comment_defaults.sql'),
  ('0008_comment_body_is_source.sql'),
  ('0009_comment_moderation_queue_index.sql'),
  ('0010_comment_author_is_owner.sql'),
  ('0011_counters.sql'),
  ('0012_counter_constraints.sql'),
  ('0013_counter_defaults.sql'),
  ('0014_post_likes.sql'),
  ('0015_audit_logs.sql'),
  ('0016_idempotency.sql'),
  ('0017_idempotency_comments.sql'),
  ('0018_mail_settings.sql'),
  ('0019_mail_drop_enabled.sql'),
  ('0020_mail_templates.sql'),
  ('0021_mail_owner_key.sql'),
  ('0022_mail_owner_key_default.sql')
ON CONFLICT (name) DO NOTHING;
