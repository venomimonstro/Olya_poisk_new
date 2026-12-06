# Identity local verification
Go 1.23.2 linux/amd64, three exact source files transferred from commit 19616ef4219563e62449df63bf1312e918878674:
credentials.go 53a6554df4f5d0c754a73ac817ef64de9af8da92
credentials_test.go ab1fac57b4e252d709acb7d51a4fe09b22f12430
smtp.go fb681e456a0a596bf90be22ac9f88408395b4e74
Local git hash-object matched all three remote blobs. GO111MODULE=off go test -race -count=1 -v . PASS (3 tests); GO111MODULE=off go vet . PASS. Covers email normalization/rejection, OTP HMAC binding, random session credentials and canonical parsing. SMTP adapter compiled but no real SMTP connection. HTTP handler, store, migration and new executable were not compiled/tested in this subset.

Added private oly-id service and separate retention timer/role. Credentials are loaded from files; placeholder hostnames in examples must be replaced explicitly. Default systemd egress is loopback-only, so actual SMTP remains blocked until provider-specific allowlist and independent firewall are installed and verified. Do not remove all egress restrictions. Retention batches remove expired challenges after 1 day, expired sessions after 7 days and old unused address throttle rows after 7 days. Maintenance role is trusted and can delete session/challenge data; stronger narrow DB functions and negative tests needed before commercial deployment. No account deletion. No emails sent, no account created remotely. Full Go 1.26 build, TLS SMTP test, SQL and service activation pending. Production gate CLOSED.
