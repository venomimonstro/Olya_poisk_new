# Olya AI: IP preview upgrade

Run on the existing root-managed VPS checkout:

    cd /root/aionet
    git pull --ff-only origin main
    bash scripts/update_chat_preview.sh 45.144.177.99

The script builds and tests before making changes, backs up PostgreSQL and existing binaries, applies migration 0071 using the migration ledger, creates the restricted chat runtime login, then updates only the AIONET IP-preview proxy. It does not reinstall Manticore or PostgreSQL. On failed activation it restores prior binaries and proxy; additive schema changes remain. Existing immutable release receipts do not represent these preview hotfix binaries. The standalone chat binary is installed in /usr/local/lib/aionet; it is not yet part of the versioned release installer.

Public chat uses HTTPS 443, admin uses the existing HTTPS 8443 and operator Basic authentication. Existing self-signed IP certificate must be valid for the IP; a trusted certificate is required before public production. Do not enter API keys if certificate identity has not been verified. Admin API key is never echoed, but is stored in PostgreSQL (not encrypted at rest); keep database dumps private.

AI is off by default on first installation. Save a Polza API key, use the model-list check, select a chat-completion model, set daily limits and a reviewed budget. The check calls authenticated GET /api/v2/balance and the model catalogue; it verifies the key and available balance without a paid completion. It does not prove permission for every model. Verify an actual chat request and cost_rub. Shared ai.budget is reserved before each paid call; unknown charges pause subsequent calls. Operator must set provider-side caps. The conversational response is not grounded search and does not replace the existing extractive RAG interface.

Guest quota uses both browser token and HMAC of IP (IPv6 /64); account quota uses verified identity.sessions, not a claimed email or cookie alone. Existing identity runtime/SMTP must be enabled and configured separately. History retention is seven days after last activity, with hourly bounded cleanup; admin access is disclosed to users. Guests can delete their own dialogues. Blocking a guest network address can affect multiple users. System prompt restrictions are instructions, not a hard content filter.

Production acceptance still requires real provider test, identity integration on final HTTPS origin, review of Russian data protection and cross-border transfer obligations, retention/backups policy, model moderation and load testing.
