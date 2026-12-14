# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (alle Prüfungen bestanden; `git diff main -- modules/spenden/internal` leer, AK 1 erfüllt)

## Geprüft
- Body für Sache: `kind: "IN_KIND"`, `donor_id`, `received_on`, `amount_cents`, `earmark`, `consideration`, optional `member_obligation`, `in_kind.*` mit den Feldnamen des README (S3-i); `method` wird entfernt, `not_service: true`, `valuation_note` nur bei nichtleerer Notiz, `purchase_price_cents` nur bei `held_under_year`. Passt zum Backend.
- Geld-Body unverändert (kein `kind`, `method` bleibt); in den Geld-Tests ist nur der Helfer `fillDonation` um die Wahl „Geld“ ergänzt. Das ist wegen der Pflichtangabe nötig und kein Verhaltensbruch.
- Fake-Server: Reihenfolge und Codes entsprechen `validateInKind` im README (Text, Fragen, Preis, Wertgrundlage, Notiz, `not_service`, zuletzt `value_above_cost` am Feld `amount_cents`), `method` als `OTHER`, Hinweise `in_kind_*` mit Vorrang von R11, `409 not_money`, Sammelbestätigung und Lauf nur Geld, `kind` gegen die Art geprüft.
- Zuordnung von Serverfehlern über `field` (`SERVER_FIELDS`), Fokus springt zum ersten Fehler, unbekanntes Feld fällt auf den Alert zurück.
- `issue-dialog`: `SINGLE_IN_KIND` bei Einzel und Ersatz im Einzelmodus, im Jahresmodus kein `kind`. `canProve` und `openYears` nur `MONEY`.
- Tests `inkind.test.tsx` decken AK 2–11 ab, AK 12 deckt der e2e-Ablauf `sachspende.spec.ts` ab (laut Build grün, 32/32).
- `steps.ts` `confirmRestore`: Das `page.reload()` steht innerhalb des Locks und nur in dieser Funktion, Wirkung nur auf Abläufe, die den Restore-Zustand bestätigen. Es verhindert einen veralteten Banner und hat keine Seiteneffekte auf andere Abläufe.

## Befunde
1. [niedrig] web/spenden/src/components/donation-dialog.tsx (`submit`) – Wird der Wert zugleich ungültig und größer als der Kaufpreis geprüft, bleibt `valueInvalid` stehen. Das ist richtig; kein Handlungsbedarf, nur zur Kenntnis.
2. [niedrig] web/spenden/src/components/donation-list.tsx – Bei `in_kind: null` steht „Sache: Angaben gesperrt“ (AK 7 verlangt „Angaben gesperrt“ bei Sache); passt, im Ausstell-Dialog steht „…: Angaben gesperrt“, was verständlich bleibt. → keine Änderung nötig.
3. [niedrig] web/spenden/src/components/issue-dialog.tsx – Beim Ersatz einer widerrufenen Sachbestätigung wird im Jahresmodus weiterhin angeboten, auch wenn `years` leer ist (nur Sachspenden offen). Das ist vorhandenes Verhalten (Auswahl bleibt leer, Pflichtfehler) → optional den Modus „Jahr“ bei leerem `years` sperren.

Keine Befunde der Stufe hoch oder mittel. Keine unnötigen Abstraktionen (`Choice` ist die gemeinsame Basis von `YesNo` und der Artwahl), keine neue Abhängigkeit, keine festen Farben, keine Speicherung der Sachangaben außerhalb des Dialogzustands.

Urteil: OK
