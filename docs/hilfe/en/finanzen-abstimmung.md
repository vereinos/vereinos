# Reconciliation with the sources

Donations, fees and other modules send their booking suggestions to the [ledger inbox](/hilfe/finanzen-eingangskorb) of the club treasury. On the [audit page](/hilfe/finanzen-pruefung#pruefseite), the section **Reconciliation with the sources** shows whether everything a source reported for the year has reached the treasury and is decided.

## How the reconciliation works {#abstimmung}

The treasury asks every connected source in turn which entries it has for the chosen year and compares them with the ledger inbox. Only the identifiers of the entries are compared, no sums.

This happens each time you open the audit page or tap **Reconcile again**, and takes up to 20 seconds. The audit page itself is there before. Nothing is stored: the reconciliation shows the state of now, with the time below the result. It does not go into the audit draft or the audit report.

Only one reconciliation runs at a time. If someone else is reconciling right now, wait a moment and tap again.

Besides **Audit the books**, the reconciliation needs the right to read the cash book. The auditor role has both.

At the top stands the result over all sources:

- **The treasury and the sources match** – everything has arrived and is decided. Only then is this sentence shown.
- **The treasury and the sources differ** – something is missing or too much at one source. Look at this first.
- **Not every source answered completely** – then nothing can be said. Reconcile again later.
- **Not everything is fetched or decided yet** – no difference, but the ledger inbox is not done yet.

## What the groups mean {#gruppen}

For each source, the cutoff and the groups with count and amount are shown:

- **booked**, **matched** – fine.
- **ignored (before the cutoff)** – was booked by hand before the source was connected.
- **ignored (other reason)** – someone ignored the suggestion on purpose. The reason is in the ledger inbox.
- **outdated** – the source sent a newer state of the entry.
- **still open** – fetched but not decided yet. Whoever may book does this in the ledger inbox; the link leads to the open suggestions of the source in the year.
- **not fetched yet** – the source has new entries. Whoever may book fetches them in the ledger inbox with **Fetch now**.
- **missing in the treasury** – the source lists an entry the treasury should already have received when fetching. That must not happen. Tell the treasurer and the administration.
- **no longer in the source** – the treasury has the entry, but the source no longer lists it for the year. For example, it was deleted there or moved to another day. Each entry leads to its suggestion in the ledger inbox; ask the treasurer.

The last two groups are always shown, even with 0. Each list shows at most 1000 entries and says when there are more.

## When a source does not answer {#stoerungen}

Instead of the groups, the page then says what is wrong and what to do:

- **cannot be reached** or **busy** – reconcile again later. If it stays so, ask the administration.
- **time ran out** – the sources are asked one after the other, and the 20 seconds were up. Reconcile again.
- **changed during the reconciliation** – the source was just restored. Reconcile again.
- **answer unusable**, **no longer there** or **too many entries** – the administration clears this up.

The reconciliation counts no disturbance in the ledger inbox and sends no notification.
