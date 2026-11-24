# Record of processing activities (Art. 30 GDPR)

- **Controller:** \# TSV \<Beispiel> \| Imker
- **Address:** Lindenweg 1\
  09111 Chemnitz
- **Representation (board):** Erika Muster\
  Max Muster
- **Contact:** vorstand@example.org
- **Data protection officer:** Dr. Daten \<dsb@example.org>
- **As of:** 2026-11-04 09:30 UTC

## Core

### members

| Item | Content |
| --- | --- |
| Purpose | Mitglieder (en) |
| Data subjects | Mitglieder (en) |
| Data categories | Name (en) |
| Legal basis | Art. 6 (en) |
| Recipients | Niemand (en) |
| Retention | Austritt (en) |
| Categories of recipients | Authorised persons in the club |
| Transfers to third countries | None |
| Storage | `members` |

### member_email

| Item | Content |
| --- | --- |
| Purpose | Contact by e-mail: invitations (e.g. to the general meeting) and notices of the club. |
| Data subjects | Members of the club. |
| Data categories | E-mail address. |
| Legal basis | Art. 6(1)(b) GDPR (membership under the statutes). |
| Recipients | None. Only authorised persons in the club can see it (core.members.read); modules do not receive it. |
| Retention | Like the member: until leaving, then as many full calendar years after the year of leaving as the club has set; on request at once. If the club turns the field off, it is erased for every member at once. Backups hold it up to 14 days longer. |
| Categories of recipients | Authorised persons in the club |
| Transfers to third countries | None |
| Storage | `members` |

### member_address

| Item | Content |
| --- | --- |
| Purpose | Postal address: invitations and letters of the club by post. |
| Data subjects | Members of the club. |
| Data categories | Street and house number, postal code, city, country (as far as turned on). |
| Legal basis | Art. 6(1)(b) GDPR (membership under the statutes). |
| Recipients | Authorised persons in the club (core.members.read). Modules only with "read the postal address of members" (core.register.address) and the consent of the administration, per member for a document (record module_member_address). |
| Retention | Like the member: until leaving, then as many full calendar years after the year of leaving as the club has set; on request at once. If the club turns the field off, it is erased for every member at once. Backups hold it up to 14 days longer. |
| Categories of recipients | Authorised persons in the club |
| Transfers to third countries | None |
| Storage | `members` |

### member_birth_date

| Item | Content |
| --- | --- |
| Purpose | Date of birth: assignment to youth and age groups, honours. |
| Data subjects | Members of the club. |
| Data categories | Date of birth. |
| Legal basis | Art. 6(1)(b) GDPR (membership under the statutes). |
| Recipients | None. Only authorised persons in the club with the separate right core.members.birthdate can see it; modules do not receive it. |
| Retention | Like the member: until leaving, then as many full calendar years after the year of leaving as the club has set; on request at once. If the club turns the field off, it is erased for every member at once. Backups hold it up to 14 days longer. |
| Categories of recipients | Authorised persons in the club |
| Transfers to third countries | None |
| Storage | `members` |

### mail

| Item | Content |
| --- | --- |
| Purpose | Purpose e-mail |
|  | • Fees: Pre-notification, Payment reminder |
|  | • \# Chat \| \<mail> |
| Data subjects | Board |
| Data categories | Mailbox |
| Legal basis | Art. 6(1)(f) GDPR |
| Recipients | nobody |
| Retention | until changed |
| Categories of recipients | None |
| Transfers to third countries | None |
| Storage | `settings` |

## Technical and organisational measures (Art. 32 GDPR)

- Encrypted transfer: connections to the core run over HTTPS (TLS), with its own automatically renewed certificate or behind a proxy of the club. The core reaches modules only internally, with a signed call per request.
- Sign-in: with a passkey and user verification, without a password, or through an external provider the club enables. An authenticator app serves as second factor; sensitive changes need a fresh confirmation with passkey or code.
- Roles and rights: every administrative function needs its own right, which the core checks on every request. Modules get only the rights of their manifest and pseudonymous identifiers that differ per module.
- Audit log: administrative actions are recorded with time, actor and target in a chained log secured against changes, without names and contents.
- Encrypted backups: core and modules are backed up nightly and encrypted with age; the secret key never lies on the server. The core deletes old backups after the retention period.
- Container hardening: modules run rootless, with a read-only file system, without capabilities, with memory and CPU limits and without internet unless they ask for it openly. Every module has its own database.
- Retention periods: the core deletes by the periods of this record itself and passes final erasures on to every module until they are confirmed.
- More on this, also what the club should add itself, is in the help at /hilfe/verarbeitungsverzeichnis.
