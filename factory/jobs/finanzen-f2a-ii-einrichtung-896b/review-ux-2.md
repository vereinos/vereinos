# UX-Review Runde 2
Geprüft: Commit c8b194b0 (Diff `settings.tsx`, `de.json`, `en.json`), Build „Runde 2“. Der Code lief nicht im Browser.

## Befunde
1. [niedrig] `pages/settings.tsx` – Reihenfolge ist behoben: Jahr zuerst, Karten mit „2.“ und „3.“, „erledigt“ mit Häkchen nur bei vorhandenem Inhalt, Satz zur Reihenfolge im Untertitel. Das Jahr hat keine eigene „erledigt“-Marke, aber die Zahl im Titel genügt. Der Untertitel ist lang, bleibt aber lesbar. → Kein Handlungsbedarf.
2. [niedrig] `ledger.emptyText` – nennt jetzt Weg und Reihenfolge („unter ‚Einrichten‘: erst das Jahr, dann die Konten“). Ohne Recht nimmt `ledger.setUpOther` denselben Satz wie `noAccess.setup` und nennt den Ansprechpartner (Vorstand oder Kasse). de und en sind gleich. → Kein Handlungsbedarf.
3. [niedrig] `accounts.opening_locked`, `openingText` – nennen Grund und Weg (Korrekturbuchung). Klar und freundlich, de/en gleich. Die Sperre zeigt sich weiter erst nach dem Versuch; das ist in der Spec als „Später“ vorgesehen. → Später in der Liste anzeigen.
4. [niedrig] Weitere Texte (Rückfrage Jahr, Rolle, Kleinunternehmer, Kostenstellen, Vorlagen, „überzogen“) sind verständlicher, ohne Jargon, und de/en stimmen überein. Offen bleiben bewusst: „weiß ich nicht“ bei Kleinunternehmer und „frei“ bei Feldern wie IBAN. → Nur Hinweis, kein Blocker.

Alle mittleren Befunde aus Runde 1 sind behoben.

Urteil: OK
