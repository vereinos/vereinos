# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht erneut ausgeführt (laut Auftrag); Protokoll im Worktree `.cache/check-r2.log` zeigt „✓ all checks passed“ (30/30 Tests grün).

## Befunde

Geprüft gegen UX-Review Runde 1 (Befund 1, mittel) und `build.md` „## Runde 2“. Commit e7390fc ändert ausschließlich zwei i18n-Texte (`de.json`, `en.json`) und die zugehörigen Testerwartungen (`home.test.tsx`, `i18n.test.tsx`), keine Logik.

- `memberLeft`: Text ist jetzt zeitformneutral formuliert („…gehört zu einem Mitglied, das ausgetreten ist oder austreten wird… Ab dem Austritt wird dieses Konto dann gesperrt.“ / „…who has left or is leaving… This account will then be locked from the leaving date.“). Das behebt UX-Befund 1 genau wie vorgeschlagen und bleibt eine reine Textänderung ohne Code-/API-Auswirkung.
- `memberErased`: zusätzlich „zweiten Konto“ → „anderen Konto“ (Konsistenz mit `memberLeft`) und „gesperrt“ → „gesperrt und gelöscht“. Letzteres habe ich gegen `docs/datenschutz/anmeldung.md` geprüft: Der tägliche Lauf sperrt ein solches Konto (`account.lock`, `reason=member_left`) und löscht es im selben Lauf (`account.delete`, `reason=member_erased`) – der neue Text ist also sachlich zutreffender als vorher, nicht nur kosmetisch. Diese Erweiterung ging über den eigentlichen UX-Befund hinaus, ist aber im Build-Bericht begründet und unstrittig.
- Tests: `home.test.tsx` deckt beide Gründe (`member_left`, `member_erased`) in de und en ab und prüft sichtbaren Text im Alert (Verhalten, nicht Implementierung); `i18n.test.tsx` prüft dieselbe Formulierung in der allgemeinen i18n-Vollständigkeitsprüfung. Keine Lücken erkennbar.
- JSON-Struktur beider Locale-Dateien bleibt gültig (geprüft), Einrückung und Schlüssel unverändert bis auf die beiden Werte.
- Keine Logikänderung in `home.tsx` oder im Kern – Risiko für Stabilität/Ressourcen gleich null.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
