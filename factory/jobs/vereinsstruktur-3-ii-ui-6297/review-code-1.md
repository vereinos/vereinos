# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/app/src/lib/roles.ts (`isSensitiveRight`) – Spiegelt `roles.Sensitive` im Kern (core/internal/roles/groups.go:481) von Hand; bei einer Änderung im Kern würde die Anzeige der sensiblen Rechte im Dialog stillschweigend abweichen. Nur Anzeige, der Server entscheidet weiter → Kommentar mit Verweis auf die Go-Funktion (ist vorhanden) genügt; optional später den Kern die Liste mitschicken lassen.
2. [niedrig] web/app/src/pages/admin-group.tsx:82 – `fetchAll` lädt jetzt `listGroups` und `getGroup`; die Liste dient nur noch für `otherKeys` (Schlüssel-Kollision). Eine zusätzliche Anfrage je Seitenaufruf, vertretbar → bei Gelegenheit nur laden, wenn `write` gilt.
3. [niedrig] web/app/src/components/reach-confirm-dialog.tsx:49 – Wird die Seite abgebaut, während der Dialog offen ist, bleibt das Promise von `withReach` unerfüllt. Ohne Folgen (Zustand weg, keine Anfrage offen) → keine Änderung nötig.

Geprüft ohne Befund: `confirm_reach` stammt nur aus der 409-Antwort (`reachToConfirm`), nie aus dem Client; Abbrechen sendet nichts (`ReachCancelled`); neues 409 zeigt neues N, Fokus bleibt auf „Abbrechen“; Dialoge per Portal mit `stopPropagation` gegen das Editor-Formular; Herkunft lädt erst beim Aufklappen, Gruppennamen nur mit `core.groups.read`, nichts in Logs oder `localStorage`; Sperre „nur am Computer“ nur bei Gruppen mit Rolle, Umbenennen bleibt frei; `groups` in `DesktopViewAreas` und `DESKTOP_ONLY_AREAS` in gleicher Reihenfolge; Transport-Texte und Hilfe-Anker vorhanden; Akzeptanzkriterien 1–10 und 12 durch Tests bzw. grüne Prüfung abgedeckt, Kriterium 11 laut build.md mit browsercheck (Exit 0) belegt.

Urteil: OK
