# Ledger inbox

The **ledger inbox** of the [club treasury](/hilfe/finanzen) collects payments from other modules, such as daily donation totals or fee collections. You check them and take them into the treasury. The treasury never books by itself: every suggestion waits until a person books or ignores it. How that works is under [Deciding suggestions](/hilfe/finanzen-eingangskorb-entscheiden).

Anyone with the right **Read** can look at the ledger inbox. Connecting sources, fetching and deciding need **Book** as well. A sub cash box does not see the ledger inbox.

How to get there: tap **Ledger inbox** in the menu. With more than five destinations in the menu, you find it under **More**. While suggestions or open conflicts wait, the **Overview** and the **Cash book** show a line with their number and the button **To the ledger inbox**.

## Sources {#quellen}

A source is a module that offers suggestions, for example **Donations** or **Fees**. Every connected source stands on a card at the top with:
- the **cutoff date**,
- the time of the last successful fetch,
- the number of **open suggestions** and **open conflicts**,
- a hint when the source is disturbed (see Disturbances below).

**Show suggestions** filters the list to this source. If you no longer need a source, you can [disconnect](/hilfe/finanzen-eingangskorb-trennen#trennen) it and connect it again later.

Without a source, the wizard **Connect a source** opens by itself. It has three steps: choose the source, set the cutoff date, check and **Connect**.

- **Later** closes the wizard and keeps the chosen source and cutoff on this device. A hint with **Continue** stays and opens the wizard where you left off.
- **Not now** closes it and hides the hint. **Connect a source** at the top starts the wizard again at any time.

Only the module and the date are kept, no data of persons. A source that cannot be reached right now can be connected anyway. Fetching works once it is reachable again.

## Cutoff date {#stichtag}

The cutoff separates old from new: entries **before** the cutoff you have mostly booked by hand already. The treasury fetches them but does not suggest them. You find them under the filter **Ignored** with the reason “before the cutoff”. So nothing counts twice.

The suggestion is January 1st of the earliest open fiscal year. The cutoff must lie in an open year. If in doubt, choose it earlier: a suggestion too many you ignore with “booked by hand already”.

The cutoff can be changed as long as nothing from the source is booked or linked. A reversed booking still counts: then it stays fixed. When it is fixed, the card of the source says why. If something is only linked and nothing booked, it can be changed again once you [remove the last link](/hilfe/finanzen-eingangskorb-verknuepfen#loesen). Before the first booking the page of the suggestion reminds you of this.

To change it, tap **Change cutoff** on the card of the source and pick the new day. **Show what changes** tells you what changes in the list, without changing anything yet. Only **Change cutoff** makes the new day count; what you ignored yourself stays ignored.

- **Later:** open suggestions before the new day then stand under **Ignored** with “before the cutoff”.
- **Earlier:** entries from the new day on come back as open suggestions, unless the source replaced or reversed them.

The list is complete after the next fetch: the treasury then reads all entries of the source once more, nothing comes in twice. That happens once a day by itself, at once with **Fetch now**.

## Fetching {#abholen}

The treasury fetches once a day by itself. **Fetch now** on a card fetches one source at once, **Fetch all** at the top fetches every source. It takes at most about 30 seconds. While it runs, the buttons are off.

Afterwards there is one line per source: how many suggestions are **new**, how many were **ignored** at once or **replaced** by a newer state, and how many **conflicts** came up. If it says “There is more”, tap **Fetch again**.

Only one fetch runs at a time. After a restore of the treasury it fetches nothing until the document numbers in the cash book are confirmed.

## Disturbances {#stoerungen}

If fetching fails, the card names the cause, since when it lasts and what to do:
- **cannot be reached:** the module does not answer. Fetch again later. If it lasts, tell the administration; they check whether the module runs.
- **delivers invalid data:** the module sends data the treasury cannot read. There is nothing you can do here; the administration should update the module.
- **no longer installed or switched off:** the administration can install the module again or switch it on.
- **problem with storage on this server:** the treasury itself could not store the suggestions. This is not a fault of the source. Fetch again later; if it lasts, tell the administration.
- **system cannot be reached right now:** this is not about the source. The card shows the last state stored. Try again in a few minutes.

Until the disturbance is fixed, no new suggestions come; those already here stay. From the third failure in a row, the role for notifications gets a message, without amounts. The daily run keeps trying once a day, **Fetch now** works at any time. Once a fetch succeeds again, the hint disappears.
