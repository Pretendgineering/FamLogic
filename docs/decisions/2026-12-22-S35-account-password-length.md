# Account password length is 10 everywhere (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering default, spec §12.3; the spec states no account-password length).

- The server has always required 10 characters (`identity.MinPasswordLength`). The Android setup and join screens said 10; the web join screen said 10; the web setup screen said 12. The web setup label now says 10, so all screens match the server.
- Not changed: the setup password (`FAMLOGIC_SETUP_PASSWORD`) and the recovery kit passphrase stay at 12 characters, as the owner decided.
- Taylor can raise the account minimum by changing the one server constant and the four labels.
