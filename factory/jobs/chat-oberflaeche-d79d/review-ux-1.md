# UX-Review Runde 1

## Befunde
1. [niedrig] `web/chat/src/components/composer.tsx` – Der Hinweis „Enter sendet, Umschalt + Enter macht eine neue Zeile“ (`composer.hintDesktop`) ist nur `sr-only`, also für sehende Desktop-Nutzer unsichtbar. Gerade seltene Nutzer (Vorstände, ältere Mitglieder) kennen die Enter-sendet-Konvention evtl. nicht und schicken versehentlich eine unfertige Nachricht ab → Hinweis zusätzlich sichtbar (z. B. als kleine Fußzeile unterm Feld, ggf. nur beim ersten Fokus) anzeigen, nicht nur für Screenreader.
2. [niedrig] `web/chat/src/components/conversation-list.tsx` / `new-conversation.tsx` – Beim ersten Öffnen von „Neues Gespräch“ ohne vorhandene Gespräche ist der Weg klar („Neues Gespräch“-Knopf + Datenschutzsatz). Für Gruppen gibt es in 2a aber keine Erstellmöglichkeit, obwohl die API es kann (laut Spec bewusst „Nicht im Umfang“) – kein Befund, nur zur Kenntnis: Falls Nutzer eine Gruppe erwarten, fehlt ein erklärender Hinweis in der Oberfläche selbst (nicht nur im Build-Bericht). Da explizit aus dem Umfang genommen und dokumentiert, keine Einstufung als Mangel.
3. [niedrig] `web/chat/src/locales/de.json`/`en.json` – Texte sind durchgehend klar, freundlich, ohne Fachjargon, Fehlermeldungen sagen was zu tun ist („Warte einen Moment und sende noch einmal“, „Melde dich neu an, um weiterzuschreiben“). de/en-Schlüssel sind vollständig deckungsgleich (durch Test abgesichert). Kein Mangel, nur positiv vermerkt.

## Positiv geprüft (kein Befund)
- **Zustände:** leer (`list.empty` + Knopf + Datenschutzhinweis), lädt (`app.loading`, `role="status"`), Fehler (`app.failed` mit „Erneut versuchen“, Composer-Fehler mit erhaltenem Text), ohne Namen-Verzeichnis (`names.unavailable`/„Ehemaliges Mitglied“ + Banner `names.banner`), Sitzung abgelaufen/abgemeldet (eigene Seiten mit Fokus auf Überschrift) – alle bedacht. Eine KI ist in diesem Teil nicht vorhanden (laut Spec „Nicht im Umfang“), daher kein KI-Fallback nötig.
- **Assistent:** Spec schließt einen Assistenten für Teil 2a bewusst aus („der leere Zustand erklärt den ersten Schritt“); das ist konsistent umgesetzt, kein „Später“/„Jetzt nicht“ nötig, da kein Assistent eingeführt wird.
- **Ablauf:** wenige Schritte (Liste → Verlauf → Senden; `/neu` → Klick startet sofort das Gespräch), sinnvoller Default-Fokus (Composer-Feld nach Öffnen eines Gesprächs), nichts wird doppelt eingegeben, stille Sitzungserneuerung ohne Nutzeraktion mit Wiederherstellung von Route/Entwurf.
- **Texte:** einheitliche, einfache Sprache in de/en, Fehlertexte handlungsorientiert, über i18n (keine Hardcodierung gefunden).
- **CLI:** keine CLI-Änderungen mit Nutzertexten in diesem Diff; Begriffe in `modules/chat/README.md` (Gespräch, Verlauf, Mitglied, Anmeldung) stimmen mit der Oberfläche überein.
- **Barrierefreiheit:** `role="log"` im Verlauf, `aria-live` beim Zeichenzähler, Fokus-Management im Menü (⋮) und bei Sitzungs-Seiten, Zielgrößen ≥ 48 px (`min-h-12`/`min-h-16`), Tastaturbedienung des Menüs (Escape/Tab).

Urteil: OK
