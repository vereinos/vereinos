# UI-Review Runde 1

## Geprüft
- `git -C WT diff main...HEAD` (UI-relevante Dateien: `apiary-list.tsx`, `apiary-detail.tsx`, `treatment-lot-field.tsx`, `locales/de.json`, `locales/en.json`).
- Browserbericht `WT/.cache/browsercheck/helfer-sicht/report.md` und Screenshots (`imkerei/grundablauf`, 360 px/Desktop × hell/dunkel).

## Befunde
Keine Befunde der Stufe hoch oder mittel.

1. [niedrig] `web/imkerei/src/pages/apiary-list.tsx:134` – `actions={apiaries.length > 0 && create}` übergibt im falsy-Fall den booleschen Wert `false` statt `undefined`/`null` als `actions`-Prop. React rendert `false` zwar nicht sichtbar, sauberer wäre aber `apiaries.length > 0 ? create : undefined`, falls `PageHeader` die Prop z. B. für ARIA-Zwecke auswertet. Kein sichtbarer Fehler, daher niedrig.
2. [niedrig] Die Browserprüfung deckt den neuen Text „Stand von …“ / „Halterin/Halter: …“ nicht sichtbar ab (Testkern hat nur eine Person, keine geteilten Stände in den Screenshots). Das ist in der Spec unter „Später“ ausdrücklich vertagt und durch Vitest (`helper-view.test.tsx`) abgedeckt – kein neuer Mangel, nur zur Kenntnis.

## Einzelprüfungen
- **Futtersorten-Link im Kopf von `/apiaries`:** entfernt (`Droplets`-Import und Button gelöscht), `PageHeader.actions` zeigt nur noch „Stand anlegen“. Screenshot `grundablauf/*/15-menu-mehr.png` bestätigt, dass „Futtersorten“ weiter über das „Mehr“-Menü erreichbar ist.
- **Halter-Name:** `apiary-list.tsx` zeigt `{{a.isShared && a.ownerName && <span>{t('apiary.ownerOf', {name})}</span>}}` in der Karte, `apiary-detail.tsx` entsprechend „Halterin/Halter: …“ neben `RoleBadge`. Beides reiner Text ohne Link, keine festen Farben, nutzt bestehende Layout-/Typo-Klassen (`flex flex-wrap items-center gap-2`), keine Inline-Styles. Ohne Namen erscheint nichts (kein Platzhaltertext „Unbekannt“), wie gefordert.
- **`treatment-lot-field.tsx` mit `stockAccess`:** verwendet weiterhin dieselbe `<select>`/`Field`-Komponente für `own` und `keeper`; keine neue UI-Komponente, kein Theme-Bruch. Für `keeper` wird der Lagerhinweis („Im Lager: …“, „Keine offene Charge“) korrekt unterdrückt (`source?.quantity === undefined`).
- **i18n:** neue Schlüssel `apiary.ownerOf` und `apiary.owner` in `de.json` und `en.json` vorhanden, keine hartkodierten Texte im Diff gefunden.
- **Material 3 / Tokens:** keine neuen festen Farbwerte oder Inline-Styles im Diff; es werden ausschließlich bestehende Klassen und Komponenten (`Card`, `Button`, `Field`, `PageHeader`) wiederverwendet.
- **Responsiv/Kontrast/Dark-Light:** Browserbericht meldet 80/80 grün (360 px und Desktop, hell und dunkel) für alle Abläufe inkl. `imkerei/grundablauf`, `imkerei/freigaben`, `imkerei/behandlungen`, `imkerei/lager`. Stichprobe der Screenshots (Stand-Detail, Stand-Liste über Menü, Mehr-Menü) zeigt saubere Darstellung in hell/dunkel ohne Überlauf.
- **Barrierefreiheit:** axe im Selbsttest aktiv, keine neuen Befunde; Hinweise „axe ungeprüft 68“ und „Ziele < 48 px (mobil) 52“ laut Build-Bericht unverändert gegenüber vorher (kein neuer Regressionsbefund durch diese Änderung erkennbar).
- **PWA/CSP:** keine externen Schriften/CDNs im Diff; CSP im Bericht unverändert restriktiv (`default-src 'self'; …`).
- **Akzeptanzkriterium 9 (Spec):** laut `docs/browserpruefung.md`-Änderung und Screenshot bestätigt grundablauf, dass `/apiaries` im Kopf keinen Futtersorten-Link mehr hat und das Menü weiter dorthin führt.

Urteil: OK
