# batch.test.tsx stabil machen

web/imkerei/src/batch.test.tsx scheitert in Gesamtläufen von ./scripts/check unter Last sporadisch (Label nicht gefunden), einzeln grün. Ursache finden (z. B. getBy direkt nach asynchronem Rendern, fehlendes await/findBy, zu kurze Zeitlimits, Fake-Timer nur für Date), beheben, ohne Abdeckung zu verlieren.

## Akzeptanzkriterien
1. Ursache in build.md benannt.
2. `cd web && pnpm --filter imkerei exec vitest run src/batch.test.tsx` 20x in Folge grün, auch parallel zu Last (z. B. gleichzeitig zweiter vitest-Lauf).
3. ./scripts/check grün (# skipped 0).
