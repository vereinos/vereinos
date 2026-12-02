# Reconciliation with the sources

Donations, fees and other modules send their booking suggestions to the [ledger inbox](/hilfe/finanzen-eingangskorb) of the club treasury. On the [audit page](/hilfe/finanzen-pruefung#pruefseite), the section **Reconciliation with the sources** shows whether everything a source reported for the year has reached the treasury and is decided.

## How the reconciliation works {#abstimmung}

The treasury asks every connected source in turn which entries it has for the chosen year and compares them with the ledger inbox. Only the identifiers of the entries are compared, no sums.

This happens when you open the audit page or tap **Reconcile again**, and takes up to 20 seconds. The audit page itself is there before. If you come back within a minute, for example from the ledger inbox, you see the last result with its time; for a new one tap **Reconcile again**.

A result can be recorded up to 15 minutes after the reconciliation. It goes into the audit draft and the audit report only if you record it with **Record this result** before you create the audit draft. How that works and what the report then says: [Recording the reconciliation](/hilfe/finanzen-abstimmung-festhalten).

Only one reconciliation runs at a time, and after one your next one comes only a few seconds later. The page waits this rest out by itself (“It goes on in a moment”). If it then says a reconciliation is running, tap again shortly after.

Besides **Audit the books**, the reconciliation needs the right to read the cash book. The auditor role has both.

At the top stands the result over all sources:

- **The treasury and the sources match** – everything has arrived and is decided. Only then is this sentence shown.
- **The treasury and the sources differ** – something is missing or too much at one source. Look at this first. If a source did not answer as well, it says so.
- **Not every source answered completely** – then nothing can be said. Reconcile again later.
- **Not everything is fetched or decided yet** – no difference, but the ledger inbox is not done yet.
- **No source connected** – then nothing was checked. What is not connected to the ledger inbox you check by hand as before.

Each source shows “answer complete” when it answered in full. It gets a green check only when, besides, nothing is open, not fetched or different.

## What the groups mean {#gruppen}

For each source, the cutoff and the groups with count and amount are shown. The cutoff is the day from which the treasury follows the source. Below each group it briefly says what it means and, where it fits, links to these suggestions in the ledger inbox.

- **booked** – taken into the cash book as a new entry.
- **matched** – nothing was booked here: the entry was assigned to an entry already in the cash book. The suggestion in the ledger inbox shows which. Look at a few samples.
- **ignored (before the cutoff)** – lay before the cutoff; until then the treasury booked by hand.
- **ignored (other reason)** – someone ignored the suggestion on purpose. Both links of “ignored” lead to the same list: it shows all ignored suggestions, each with its reason.
- **outdated** – the source changed or reversed the entry later; the newer state counts.
- **still open** – fetched but not decided yet. Whoever may book does this in the ledger inbox.
- **not fetched yet** – the source has new entries. Whoever may book fetches them in the ledger inbox with **Fetch now**.
- **missing in the treasury** – the source lists an entry the treasury should already have received when fetching. That must not happen. Pass the identifiers shown on to the treasurer and the administration.
- **no longer in the source** – the treasury has the entry, but the source no longer lists it for the year, for example because it was deleted there or moved to another day. Each entry leads to its suggestion in the ledger inbox; ask the treasurer.

The last two groups are always shown, even with 0. Each list shows at most 1000 entries and says when there are more.

## When a source does not answer {#stoerungen}

Instead of the groups, the page then says what is wrong and what to do:

- **cannot be reached** or **busy** – reconcile again later. If it stays so, ask the administration.
- **time ran out** – the sources are asked one after the other, and the 20 seconds were up. Reconcile again.
- **changed during the reconciliation** – the source was just restored from a backup or set up again. Reconcile again.
- **answer unusable**, **no longer there** or **too many entries** – the administration clears this up.
- **disconnected since …** – the source is [disconnected](/hilfe/finanzen-eingangskorb-trennen#abstimmung) in the ledger inbox and is not asked. As long as it stays disconnected, the result never says that the treasury and the sources match. Whoever may book can connect it again; otherwise it stays like this.

The reconciliation counts no disturbance in the ledger inbox and sends no notification.
