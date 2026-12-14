# UI-Review Runde 1
Geprüft: Diff main...HEAD (Web), Browsercheck 20261119T144219Z (4/4 grün: Desktop/Mobil, hell/dunkel; Screenshots 06 und 10 mobil-hell angesehen).

## Befunde
1. [niedrig] web/e2e/flows/imkerei/aktionen-offline.spec.ts – Der Browsercheck deckt `/queue` mit „Bearbeiten“/„Verwerfen“ und den Konfliktfall nicht ab; Zielgröße (≥ 48 px) und Kontrast dieser Zeilen sind nur über die gemeinsamen Button-/EditMark-Komponenten gesichert → Konfliktzustand mit „Bearbeiten“ im Ablauf einmal fotografieren.
2. [niedrig] web/imkerei/src/pages/harvest/harvest-list.tsx – Ohne Netz erscheint unter der wartenden Ernte weiterhin der rote Block „Keine Verbindung“ samt „Noch einmal versuchen“ (Screenshot 10). Die Seite wirkt dadurch wie ein Fehler, obwohl das Speichern geklappt hat → bei vorhandenen wartenden Einträgen den Fehlerblock zu einem ruhigen Hinweis abschwächen.
3. [niedrig] web/imkerei/src/locales/de.json (`saveOffline`, `submitOffline`) – Langer Knopftext bricht auf 360 px sauber um (`whitespace-normal`, Screenshot 06), Finnisch/Griechisch noch länger; wegen `max-w-full` kein Überlauf zu erwarten → Kürzung wäre nur Feinschliff, z. B. „Speichern (wartet auf Netz)“.

## Geprüft ohne Befund
- Material 3: nur Token-Klassen, keine festen Farben, keine Inline-Styles; `ActionItem`, `EditMark`, `Button`, Dialog wiederverwendet.
- Responsiv: kein Seitenüberlauf, Bedienelemente ≥ 48 px im Browsercheck (target/overflow-Prüfungen grün).
- Hell/Dunkel: beide Themen grün, axe ohne Verstöße.
- Barrierefreiheit: `role="status"`-Ansagen („ohne Netz gespeichert“, „Ernte wartet auf Übertragung“, einmalig), Liste mit `aria-label`, Zustand „wartet“ als Text statt nur Farbe, Konflikte mit erklärendem Text.
- PWA: Offline-Zustände (kein Schnappschuss, nur online verfügbare Liste) mit eigenen Texten; keine externen Ressourcen.
- Sprachen: i18n de + en vorhanden, Texte umbrechbar (`break-words`, `flex-wrap`, `min-w-0`).

Urteil: OK
