# UI-Review Runde 2
Geprüft: Commit 77a1b89 (move-dialog.tsx, hive-moves.tsx, year-report.tsx, Locales) gegen review-ui-1.md. Browserprüfung nicht neu ausgeführt.

## Stand der Befunde aus Runde 1
1. Offline-Knopf nicht fokussierbar – behoben. `ReportLink` gibt offline einen echten `Button type="button"` mit `aria-disabled="true"` und `aria-describedby` auf den sichtbaren Hinweis aus. Er ist fokussierbar, der Grund erreicht Tastatur und Screenreader. Online bleibt es ein Link im `Button asChild`.
2. Stichtag bleibt im alten Jahr – behoben. Beim Jahreswechsel setzt `setCutoff("")` auf den 1. Januar zurück (year-report.tsx:~148).
3. Kurzspalten – behoben. Die Kopfzellen sind ausgeschrieben („Honig kg“, „Behandlungen“, „Durchsichten“, „Eingewintert“ …). Die Tabelle scrollt bei 360 px weiter in einer fokussierbaren Region (Rolle, Label, Fokusrahmen), `min-w-[56rem]`. Die Seite selbst rollt nicht horizontal. Zulässig.
4. Systemfarben im Druck – unverändert vertretbar (eigenständige Go-Seite).

## Befunde
1. [niedrig] web/imkerei/src/components/move-dialog.tsx, hooks.ts, year-report.tsx, moves.test.tsx, fake-server.ts – Die Dateien wurden mit doppelten Anführungszeichen und Zeilenumbruch neu formatiert (hooks.ts: 955 Zeilen geändert, fake-server.ts: 2419). Das übrige Projekt nutzt einfache Anführungszeichen. Das macht den Diff schwer prüfbar, ist aber keine Oberflächenwirkung. → Mit der Projekt-Formatierung (einfache Anführungszeichen) zurückformatieren.
2. [niedrig] move-dialog.tsx:~190 – Der Knopf „Umsetzen“ ist bei offener Ernte, offline oder ohne Ziel `disabled` und damit nicht fokussierbar. Der Grund steht aber als sichtbarer Text (`Alert role="status"`, per `aria-describedby` verknüpft) mit Link zur Ernte, der per Tastatur erreichbar ist. Information nicht nur über Farbe. Ausreichend.

## Positiv
- Dialog: Hinweis zur offenen Ernte nur für gewählte Völker, mit `HarvestLink`; 409 zeigt Grund und Ernte als `role="alert"`. Nur Tokens und `@vereinos/ui`-Komponenten, Bedienelemente `min-h-12`, Umbruch mit `break-words` und `flex-wrap`.
- Begriff „Jahresbilanz“ einheitlich in Menü, Seite, Druck und CSV.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
