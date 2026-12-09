BEGIN;
-- Olya conversational AI: isolated application role, durable quotas and
-- private conversation history. Shared ai.budget remains authoritative.
CREATE ROLE oly_chat NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA ai TO oly_chat;
CREATE TABLE ai.chat_settings(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 enabled boolean NOT NULL DEFAULT false,
 api_key text NOT NULL DEFAULT '' CHECK(octet_length(api_key)<=512),
 model text NOT NULL DEFAULT 'deepseek/deepseek-chat' CHECK(model~'^[a-zA-Z0-9._/-]{1,128}$'),
 system_prompt text NOT NULL DEFAULT 'Отвечай на языке пользователя ясно и корректно.' CHECK(octet_length(system_prompt)<=6000),
 guest_limit integer NOT NULL DEFAULT 3 CHECK(guest_limit BETWEEN 0 AND 100),
 account_limit integer NOT NULL DEFAULT 10 CHECK(account_limit BETWEEN 0 AND 1000)
);
INSERT INTO ai.chat_settings DEFAULT VALUES;
CREATE TABLE ai.chat_daily(
 actor text NOT NULL CHECK(actor~'^[a-f0-9]{64}$'),
 day date NOT NULL,
 used integer NOT NULL CHECK(used BETWEEN 1 AND 1000),
 PRIMARY KEY(actor,day)
);
CREATE TABLE ai.chat_blocks(
 actor text PRIMARY KEY CHECK(actor~'^[a-f0-9]{64}$'),
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 512),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE ai.chat_dialogs(
 id text PRIMARY KEY CHECK(id~'^[a-f0-9]{32}$'),
 owner text NOT NULL CHECK(owner~'^[a-f0-9]{64}$'),
 guest_bucket text NOT NULL DEFAULT '' CHECK(guest_bucket='' OR guest_bucket~'^[a-f0-9]{64}$'),
 registered boolean NOT NULL,
 title text NOT NULL CHECK(octet_length(title) BETWEEN 1 AND 256),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX chat_dialog_owner ON ai.chat_dialogs(owner,updated_at DESC);
CREATE INDEX chat_dialog_updated ON ai.chat_dialogs(updated_at DESC);
CREATE TABLE ai.chat_messages(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 dialog_id text NOT NULL REFERENCES ai.chat_dialogs(id) ON DELETE CASCADE,
 role text NOT NULL CHECK(role IN ('user','assistant')),
 content text NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 16384),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX chat_message_dialog ON ai.chat_messages(dialog_id,id);
REVOKE ALL ON ai.chat_settings,ai.chat_daily,ai.chat_blocks,ai.chat_dialogs,ai.chat_messages FROM PUBLIC;
GRANT SELECT,UPDATE ON ai.chat_settings TO oly_chat;
GRANT SELECT,INSERT,UPDATE,DELETE ON ai.chat_daily,ai.chat_blocks,ai.chat_dialogs,ai.chat_messages TO oly_chat;
GRANT USAGE ON SEQUENCE ai.chat_messages_id_seq TO oly_chat;
GRANT SELECT ON ai.budget TO oly_chat;
GRANT EXECUTE ON FUNCTION ai.reserve_request(text),ai.finish_request(text,bigint,bigint),ai.configure(boolean,bigint,bigint) TO oly_chat;

-- Only a verified active session yields the stable account ID; no direct
-- identity table permissions are given to the chat application.
CREATE FUNCTION ai.chat_account(p_session bytea) RETURNS text
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT a.id::text FROM identity.sessions s JOIN identity.accounts a ON a.id=s.account_id
 WHERE octet_length(p_session)=32 AND s.digest=p_session AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()
 AND s.last_seen_at>clock_timestamp()-interval '2 hours' AND a.verified_at IS NOT NULL AND a.disabled_at IS NULL
$$;
REVOKE ALL ON FUNCTION ai.chat_account(bytea) FROM PUBLIC;
ALTER FUNCTION ai.chat_account(bytea) OWNER TO oly_ai_gate;
GRANT EXECUTE ON FUNCTION ai.chat_account(bytea) TO oly_chat;
COMMIT;
