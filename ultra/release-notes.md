# VPN Ultra 1.2.0

- Optional sing-box 1.14.11 service with AnyTLS and NaiveProxy. Supply a valid TLS certificate and private key with vpn-ultra sing-box install.
- Client traffic includes incremental VPN and sing-box counters. Polling is periodic. Restarts and resets between samples may lose usage.
- The web client form offers both listeners after service setup.
- A one-command installer verifies the release files before installation.

Linux amd64 with systemd. Back up the database, certificate files and system configuration before upgrading. Existing separate users need manual review. Both protocols passed standalone Linux HTTPS transfer tests. Full panel integration, production accounting and PostgreSQL recovery still need evaluation. The earlier Telegram MTProto connection test timed out.
