# Direct debit: mandates and collections

Direct debits need the creditor and the prefix of the mandate references, both in the [setup](/hilfe/beitraege#einrichtung). Everyone who may view fees may look; everything else needs the right **Handle direct debits and mandates**. The page [Membership fees](/hilfe/beitraege) explains charges, payments and rates.

## Mandates {#mandate}

A direct debit needs a signed **SEPA mandate** of the account holder. Under **Mandates** in the menu you see every active mandate (with **Show** the ended ones too): reference, account holder, the IBAN masked only, status, day of signature, how long it stays valid without a collection (36 months after the last collection) and for how many members it pays.

**Create mandate:** choose whether the account holder is a member or not (a parent, say), enter the name as on the account (at most 70 characters), the **IBAN** (spaces do not matter, the page checks the check digits), the day of the **signature** (not in the future) and the 1 to 20 members the mandate pays for. If the IBAN is on another mandate already, the page names its reference; only **Create anyway** creates a second one. Without the **prefix of the mandate references** (see [Setup](/hilfe/beitraege#einrichtung)) no mandate can be created.

The page of a mandate lists its payers by name and the **pre-notifications**. **Change**, **Change payers** and **Revoke** ask with a summary first.

- **Print form** opens the mandate form with the announced due days in a new window, **Report for the account holder** shows what the module keeps about the account holder; both in German or English and with the full IBAN. Allow pop-ups for the page. Without creditor details there is no form; the page then links the step of the setup.
- **Show IBAN** shows the full IBAN only after a question, only in the dialog, and every call is logged with your account.
- **Change** takes a new name or a new IBAN; the bank learns the change with the next collection.
- **Change payers** sets whom the mandate pays for; without a member it ends.
- **Revoke** records the day the account holder revoked (between signature and today). An ended mandate cannot be taken up again.

## Collection {#einzug}

Under **Collection** you find the direct debit runs with collection day, state, number of debits, total and the masked club account. **New collection** works like the charge run, in two steps:

1. **Preview:** the earliest possible collection day is preset (lead time from the setup, bank business days only); you may choose a later day up to one year after today. The preview shows count and total, the club account, the debits per mandate and the skipped charges with name and reason: no payer, direct debit without a mandate, mandate ended or expired, part of another collection already, covered by credit, or the collection is full.
2. **Create collection …** asks once more (“Create collection for 1 Dec 2026: 12 direct debits, €1,440.00”). The charges are then part of the collection and cannot be cancelled or corrected until it is discarded.

If the creditor details changed since the last collection, the preview shows the new account; tick **Creditor change checked** only after checking it. On the page of a collection, **Download file** saves the file for the bank (`lastschrift-<day>.xml`, with full IBANs, the download is logged). Upload it in online banking and delete it afterwards. Beside the collection stands the start of the **checksum**: compare it with the upload confirmation of your bank. Then note **Submitted to the bank**; there is no file afterwards. Once the bank statement shows the collection, note it as [booked](#buchen), otherwise as [rejected](#zurueckweisen). **Discard** frees the charges again; do not upload a downloaded file then. If the page says the file changed (a mandate or the creditor was changed), discard the collection and create a new one.

## Note as booked {#buchen}

Once the bank has debited the submitted collection and the credit shows on the bank statement, choose **Note as booked** on the page of the collection. This works only from the collection day on; until then the button is off and names the day. The question names collection day, number of direct debits and total. Then a payment “direct debit” dated on the collection day is recorded for each charge; the charges are paid. The head shows **Booked** with the booked amount. If it differs from the total, the page says so; this should not happen, so hand the collection to the auditors to clear it up. A booked collection can no longer be rejected.

## Rejected by the bank {#zurueckweisen}

If the bank refused the file or did not execute the collection, check the bank statement first: nothing may have been debited. Then choose **Rejected by the bank**, tick **Bank statement checked: nothing debited** and confirm with **Reject**. No payment is recorded, the charges are open again and go into the next collection. This is final.

## Return {#ruecklastschrift}

If a direct debit of a booked collection comes back, choose **Record return** at its line on the page of the collection. Enter the day as on the bank statement (from the collection day to today, at most 13 months after it) and the **reason** the bank gives. A payment “return” is recorded for each charge, the charges are open again, and the line shows “Returned on …” with the reason.

- **AM04** (insufficient funds), **MS02** (refused by the payer), **SL01** (blocked by the payer's bank): can be collected again, see [below](#wiedereinzug).
- **AC06** (account blocked), **MD06** (refund requested), **other reason**: no new collection; settle the payment with the member.
- **MD01** (no valid mandate), **AC04** (account closed): the mandate becomes invalid and ends; further direct debits need a new mandate.

The **bank fee** is optional. Enter only what the bank actually charged the club as shown on the bank statement (€0.01 to €50.00) and tick **Fee as on the bank statement, not a flat rate**; a flat fee is only allowed if the statutes or fee regulations provide for it. With MD01 there is no fee. It is paid by a member this direct debit was collected for, even if they no longer pay through the mandate. If there were several, choose who pays it. The fee is a charge of its own, “Bank fee for a return”, in the list of charges and is never collected by direct debit.

## Collecting again and pre-notification {#wiedereinzug}

The next collection does not take returned charges by itself. The preview lists them under **Collect returned items again**; only what you tick goes into the collection, and count and total follow. If the selection has changed in the meantime, the preview reloads and you tick again.

If a mandate lacks a fitting **pre-notification** (none, another day or amount, older than the change of the IBAN, or too late), the preview says so with a link to the mandate. This does not block creating the collection; still tell the account holder about the direct debit beforehand.

For this, the section **Pre-notification** stands below the notes: **Print list** opens the list per mandate (account holder, masked IBAN, amount, collection day, creditor ID) in a new window, **Download CSV** gives it as a file for a serial letter, both in German or English. Tick recollections first, or they are missing from the list. With every list the module records “list created on” with amount and day at the mandate as proof, and the notes of the preview reload. Delete the CSV file after the serial letter.

## After a restore {#wiederherstellung}

After a restore from a backup, collections wait: a banner names the time of the data. Check on the bank statement which direct debits ran since then and confirm this with the tick box; only then new collections, files and notes work again, **Note as booked** and **Rejected by the bank** too.

## Audit {#kassenpruefung}

Under **Collection → Audit** everyone who may see the fees sees which mandates and creditor data were created or changed since the last collection (neither discarded nor rejected): time, kind, mandate reference (“deleted” for a deleted mandate), the change and a shortened ID of who made it; without IBAN and names. With **Since** you choose another day, **Reset** goes back to the last collection; if there is none, the page shows the whole audit log of the last two years. **Download CSV** gives the same as a file for the audit records.
