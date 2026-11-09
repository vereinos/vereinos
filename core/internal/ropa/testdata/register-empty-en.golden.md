# Record of processing activities (Art. 30 GDPR)

- **Controller:** ________________________________
- **Address:** ________________________________
- **Representation (board):** ________________________________
- **Contact:** ________________________________
- **Data protection officer:** No data protection officer designated
- **As of:** 2026-11-04 09:30 UTC

Some details of the controller are still missing. Add them in VereinOS under Administration → Record of processing, or fill them in by hand on the blank lines above.

## Core

No processings reported.

## Technical and organisational measures (Art. 32 GDPR)

- Encrypted transfer: connections to the core run over HTTPS (TLS), with its own automatically renewed certificate or behind a proxy of the club. The core reaches modules only internally, with a signed call per request.
- Sign-in: with a passkey and user verification, without a password, or through an external provider the club enables. An authenticator app serves as second factor; sensitive changes need a fresh confirmation with passkey or code.
- Roles and rights: every administrative function needs its own right, which the core checks on every request. Modules get only the rights of their manifest and pseudonymous identifiers that differ per module.
- Audit log: administrative actions are recorded with time, actor and target in a chained log secured against changes, without names and contents.
- Encrypted backups: core and modules are backed up nightly and encrypted with age; the secret key never lies on the server. The core deletes old backups after the retention period.
- Container hardening: modules run rootless, with a read-only file system, without capabilities, with memory and CPU limits and without internet unless they ask for it openly. Every module has its own database.
- Retention periods: the core deletes by the periods of this record itself and passes final erasures on to every module until they are confirmed.
- More on this, also what the club should add itself, is in the help at /hilfe/verarbeitungsverzeichnis.
