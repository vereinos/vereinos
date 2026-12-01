# Ledger inbox

The **ledger inbox** of the [club treasury](/hilfe/finanzen) collects booking suggestions from other modules, such as daily donation totals or fee collections. The treasury never books by itself: every suggestion waits until a person books or ignores it. How that works is under [Deciding suggestions](/hilfe/finanzen-eingangskorb-entscheiden).

Anyone with the right **Read** can look at the ledger inbox. Connecting sources, fetching and deciding need **Book** as well. A sub cash box does not see the ledger inbox.

How to get there: tap **Ledger inbox** in the menu. With more than five destinations in the menu, you find it under **More**.

## Sources {#quellen}

A source is a module that offers suggestions, for example **Donations** or **Fees**. Every connected source stands at the top on a card with:
- the **cutoff date**,
- when it was last fetched successfully,
- the number of **open suggestions** and **open conflicts**,
- a hint when the source is disturbed (see Disturbances below).

**Show suggestions** filters the list to this source.

Without a source the wizard **Connect a source** opens by itself. Later you reach it with **Connect a source** at the top, as long as the core still offers a source. The wizard has three steps: choose the source, set the cutoff date, check and **Connect**.

- **Later** closes the wizard. The hint “No source connected yet” stays in full.
- **Not now** closes it too. The hint then becomes a line with the button **Connect a source**. Only this browser remembers that.

A source the core cannot reach right now can be connected anyway. Fetching works once it is reachable again.

## Cutoff date {#stichtag}

The cutoff date separates old from new: you have booked entries **before** the cutoff by hand already. The treasury fetches them, but files them as **ignored** at once with the reason “before the cutoff”. So nothing counts twice.

The suggestion is January 1st of the earliest open fiscal year. The cutoff must lie in an open year. Once connected, it is fixed.

## Fetching {#abholen}

The treasury fetches once a day by itself. **Fetch now** on a card fetches one source at once, **Fetch all** at the top every source. It takes about 30 seconds at most. While it runs, the buttons are locked.

Afterwards there is a line per source: how many suggestions are **new**, how many were **ignored** at once or **replaced** by a newer version, and how many **conflicts** came in. If it says “There is more”, tap **Fetch again**.

Only one fetch runs at a time. After a restore of the treasury nothing is fetched until the document numbers are confirmed in the cash book.

## Disturbances {#stoerungen}

When fetching fails, the card names the cause and since when it exists:
- **delivers invalid data:** The source sends something that does not fit the contract. The source has to fix it.
- **cannot be reached:** The module does not answer. Waiting often helps.
- **no longer installed or without suggestions:** The module is missing or offers nothing any more.
- **temporary problem with storage on this server:** The treasury itself could not store the suggestions. This is not a fault of the source. If it lasts, tell the person who runs the server.
- **reported as not reachable by the core:** The core cannot reach the module right now.
- **no longer reported by the core:** The core no longer knows the source.
- **core cannot be reached right now:** This is not about the source. The card shows the last state stored.

From the third failure in a row the role for notifications gets a message, without amounts. The daily run then keeps trying once a day, **Fetch now** works at any time. Once a fetch works again, the hint disappears.
