# What is under four eyes?

When [four eyes](/hilfe/finanzen-einrichten#vier-augen) is on, some steps take effect only once a second person confirms them under [Approvals](/hilfe/finanzen-freigaben). This page lists which ones and what that means while setting up.

## Scope {#umfang}

- **Needs a second person:** a [reversal](/hilfe/finanzen#storno), a [year-end closing](/hilfe/finanzen-abschluss), opening an [event cash box](/hilfe/finanzen-festkasse) and closing a cash box, a [count with a difference](#zaehlung), another [role for notifications](#rolle), switching the principle off, and six changes of accounts:
  - creating an account (bank account or cash box),
  - deactivating an account,
  - reactivating an account, a closed cash box too,
  - changing the cash mode,
  - assigning roles of a sub cash box,
  - setting the opening balance by hand.
- **Takes effect at once, without a second person:** entries (the audit lists some of them [for review](/hilfe/finanzen-pruefhinweise)), counts without a difference, every count of a bar (open till) with its takings, name, area and IBAN digits of an account, categories, cost centres, the budget, the answer about the small business, the template of categories and switching the principle on.

## Count with a difference {#zaehlung}

If you count a box where every entry is booked singly and the money differs from the cash book, the button reads **Request count**. Nothing is saved yet:

- **Until it is confirmed** the box counts as not counted: no document number, no count record, no difference entry, no closing of the box; the reminder to count goes on. Until then book nothing on the box and do not count it again.
- **A second person** with **Book** or **Confirm** may confirm it, a sub cash box never. Under Approvals they see the denominations; best compare them with the money on the table. Confirming means: this difference may be booked – not “I was there when it was counted”.
- **With the confirmation** the count and the difference entry are made in the name of the person who counted, booked on the day of the count. If the confirmation comes more than a day later, the entry still carries the day of the count and is marked as a **late entry**: so the audit sees that it was recorded later.
- **If in the meantime** something is booked on the box up to the day of the count or it is counted again, the request no longer applies: withdraw, count again, request again. Declined or expired, there is no count.

**Without a second person stay:** a count without a difference, every count of a bar (its surplus is the takings) and an ordinary expense or transfer before the count, such as an expense “shortfall” or a transfer to a bar, after which the count fits. Such entries carry a document number and the person and stand in the cash book. An entry on the category cash difference and a transfer to another cash box shortly before the count are listed by the audit page [for review](/hilfe/finanzen-pruefhinweise#regeln); an expense on another category is not detected.

## Role for notifications {#rolle}

The messages “Approval waiting”, the reminders to count, reports of disturbances and the monthly balance go to this role. Set to a role nobody reads, requests would no longer reach a second person.

So under **Set up → Settings** the button reads **Save and request the role** for another role: the answer about the small business is saved, the role waits for a second person with **Confirm** or **Set up the treasury**. The message about the request still goes to the current role; if it reaches nobody, tell the second person – the request stands under Approvals anyway. Empty and `vorstand` are the same role and need no request. If the new role no longer exists when it is confirmed, nothing takes effect.

## Order when setting up {#reihenfolge}

- **Best:** set up the fiscal year, accounts, opening balances and sub cash boxes and choose the role for notifications first, then switch the principle on. Then each of these steps takes effect at once.
- **Already on?** That works too. Each new account, opening balance, assignment and another role for notifications then becomes a request that a second person confirms.
- **In the wizard** you go on with the other steps while a request waits. A requested account appears only after the confirmation; you set its opening balance then.

## Only one person may confirm? {#eine-person}

The treasury does not check whether there is a second person. If nobody but you may confirm, you cannot switch the principle off alone, and your requests expire after 7 days. This is on purpose: nobody can get around the control alone. The way: whoever manages roles in VereinOS (usually the administration) gives a role the right “Confirm approvals as the second person” (**Confirm** for short) under **Administration → Roles** and gives it to a second person on their page under **Administration → People** ([Roles](/hilfe/rollen)). Then you request switching off, and the person with the second account confirms it under **Approvals**.

## Who may decide {#wer-entscheidet}

Only someone with the matching right ([table](/hilfe/finanzen-freigaben)) **and** “View the cash book, accounts and reports” may confirm or decline: whoever decides should see what they decide. Since version 2026.11.72 this holds for every approval.

- **If you lack the right to read,** the treasury only shows how many approvals are waiting for you and which right is missing. Without this right you cannot withdraw your own request either; it expires after 7 days. With the right to read, you do it under **Approvals**.
- **How to fix it:** whoever may manage roles in your club opens the role under **Administration → Roles** and saves it; the system fills in the right to read by itself.
- **If the only second person** has a role with “Confirm” but without the right to read, every request stays open until the role has it. The requesting person can add it too if they may manage roles. Request expired ones again.
- **Switching off does not help:** switching the principle off is an approval as well. That is on purpose.
