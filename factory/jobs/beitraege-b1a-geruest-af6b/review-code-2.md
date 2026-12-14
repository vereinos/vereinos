# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] modules/beitraege/internal/coredir/coredir.go:114 – `ForgetMember` wirkt nur, wenn der Kern das Pseudonym beim Aufruf von `/vos/erase` schon aus dem Register genommen hat (im Build als Absicht benannt, Kern ist maßgeblich) → akzeptabel; keine Änderung nötig.
## Geprüft ohne Beanstandung
- Security 1 (mittel): `ForgetMember` löscht das Pseudonym, setzt `fetched` auf null und hält dabei den Listen-Mutex. `known` fragt danach den Kern (ETag, meist 304). Ist der Kern nicht erreichbar, kommt 503 statt Cache-Treffer. `delete` auf nil-Map ist sicher. `erase` ruft sie vor `Store.EraseMember` auf; `Directory` ist nil-geprüft. Die Tests (`TestEraseForgetsMember`, `TestForgetMember`) prüfen Verhalten über die API (422 für Ermäßigung, Zahler und `payer_member`, Export leer).
- Security 2 (niedrig): Feld `Name` ist aus Sitzung und `oidc.go` entfernt, Records und `docs/datenschutz/beitraege.md` angepasst (de/en).
- Code 2 und 3 behoben (write-pins umgebrochen, README nennt das 30-s-Fenster). Code 1 bewusst unverändert, vertretbar.
- Alle Akzeptanzkriterien 1–12 weiterhin abgedeckt; die Änderung ist klein und ohne neue Abhängigkeit.
Urteil: OK
