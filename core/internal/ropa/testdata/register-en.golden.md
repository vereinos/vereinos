# Record of processing activities (Art. 30 GDPR)

- **Controller:** \# TSV \<Beispiel> \| Imker
- **Address:** Lindenweg 1\
  09111 Chemnitz
- **Representation (board):** Erika Muster\
  Max Muster
- **Contact:** vorstand@example.org
- **Data protection officer:** Dr. Daten \<dsb@example.org>
- **As of:** 2026-11-04 09:30 UTC

These modules gave no valid part; their processings are missing:

- Chat (`chat`): not reachable
- \<Kaputt> (Bad ID\`): invalid answer
- Huge \| # (`huge`): answer too large

## Core

### inbox_deliveries

| Item | Content |
| --- | --- |
| Purpose | Purpose \<inbox> |
| Data subjects | Members |
| Data categories | Categories |
| Legal basis | Art. 6(1)(b) GDPR |
| Recipients | Board |
| Retention | 1 year |
| Categories of recipients | Authorised persons in the club, VereinOS core, Processors, Third parties acting as controllers, Public authorities, unknown_cat |
| Transfers to third countries | (1) Country: US; Recipient: Recipient A; Safeguard: Adequacy decision (Art. 45 GDPR); Details: Details A (2) Country: US; Recipient: Recipient B; Safeguard: Standard contractual clauses (Art. 46(2)(c) GDPR); Details: Details B (3) Country: CH; Recipient: Recipient C; Safeguard: Binding corporate rules (Art. 47 GDPR); Details: Details C (4) Country: JP; Recipient: Recipient D; Safeguard: Derogation for specific situations (Art. 49 GDPR); Details: Details D (5) Country: XX; Recipient: Recipient E; Safeguard: unknown_sg; Details: Details E |
| Storage | `inbox_deliveries` |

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

### push

| Item | Content |
| --- | --- |
| Purpose | Push |
| Data subjects | Members |
| Data categories | Device |
| Legal basis | Consent |
| Recipients | Push service |
| Retention | until signed off |
| Categories of recipients | Processors |
| Transfers to third countries | Country: US; Recipient: Service \| #1; Safeguard: Adequacy decision (Art. 45 GDPR); Details: DPF |
| Storage | `push_subscriptions` |

## Module: Alpha \<v1> (`alpha`)

Categories of recipients, transfers to third countries and measures are missing (module uses vos-records.v1).

### notes

| Item | Content |
| --- | --- |
| Purpose | Zweck notes (en) |
| Data subjects | Mitglieder (en) |
| Data categories | Daten (en) |
| Legal basis | Art. 6 (en) |
| Recipients | Niemand (en) |
| Retention | Bis gelöscht (en) |
| Storage | `notes` |

## Module: \# Beta \| v2 (`beta`)

### tiles

| Item | Content |
| --- | --- |
| Purpose | Zweck tiles (en) |
| Data subjects | Mitglieder (en) |
| Data categories | Daten (en) |
| Legal basis | Art. 6 (en) |
| Recipients | Niemand (en) |
| Retention | Bis gelöscht (en) |
| Categories of recipients | Authorised persons in the club |
| Transfers to third countries | None |
| Storage | `tiles` |

**Measures of the module**

- Karte nur nach Klick (en)
- \# Eigene \| Maßnahme (en)

## Module: Delta (`delta`)

No processings reported.

**Measures of the module**

None of its own; the measures of the core apply (below).

## Module: Gamma (`gamma`)

### quiet

| Item | Content |
| --- | --- |
| Purpose | Zweck quiet (en) |
| Data subjects | Mitglieder (en) |
| Data categories | Daten (en) |
| Legal basis | Art. 6 (en) |
| Recipients | Niemand (en) |
| Retention | Bis gelöscht (en) |
| Categories of recipients | Authorised persons in the club |
| Transfers to third countries | None |
| Storage | `quiet` |

**Measures of the module**

None of its own; the measures of the core apply (below).

## Technical and organisational measures (Art. 32 GDPR)

- Encrypted transfer: connections to the core run over HTTPS (TLS), with its own automatically renewed certificate or behind a proxy of the club. The core reaches modules only internally, with a signed call per request.
- Sign-in: with a passkey and user verification, without a password, or through an external provider the club enables. An authenticator app serves as second factor; sensitive changes need a fresh confirmation with passkey or code.
- Roles and rights: every administrative function needs its own right, which the core checks on every request. Modules get only the rights of their manifest and pseudonymous identifiers that differ per module.
- Audit log: administrative actions are recorded with time, actor and target in a chained log secured against changes, without names and contents.
- Encrypted backups: core and modules are backed up nightly and encrypted with age; the secret key never lies on the server. The core deletes old backups after the retention period.
- Container hardening: modules run rootless, with a read-only file system, without capabilities, with memory and CPU limits and without internet unless they ask for it openly. Every module has its own database.
- Retention periods: the core deletes by the periods of this record itself and passes final erasures on to every module until they are confirmed.
- More on this, also what the club should add itself, is in the help at /hilfe/verarbeitungsverzeichnis.
