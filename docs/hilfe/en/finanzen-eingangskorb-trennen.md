# Disconnecting a source

If you connected the wrong source to the [ledger inbox](/hilfe/finanzen-eingangskorb) or no longer want suggestions from a module, you disconnect the source. Disconnecting deletes nothing and can be undone: you can connect the source again later. Disconnecting and connecting again is for those with the rights **Read** and **Book**.

## Disconnecting {#trennen}

On the card of the source, tap **Disconnect source**. The question names the number of open suggestions. They are ignored, with the reason **source disconnected**. If there are open conflicts, the question names their number too.

After **Disconnect**:

- The treasury no longer fetches from the source, neither daily nor with **Fetch all**.
- The source reports no more disturbances and does not count as disturbed in the year-end closing.
- Every suggestion is kept. None is booked; ignored and settled ones keep their state.
- A suggestion with the reason **source disconnected** stands under **Ignored** for one year. It cannot be taken back on its own; it comes back when the source is connected again.
- An open conflict stays open. You can only keep it. Until then it holds up the year-end closing.

The card then shows **Disconnected since** with the day. The audit log records when it was disconnected and by whom.

If the number of open suggestions changed while the question was open, nothing is disconnected. The question then shows the new number. Check it and tap **Disconnect** again.

## When disconnecting does not work {#nicht-moeglich}

A source can be disconnected as long as nothing from the source is booked or linked. A reversed booking still counts. Instead of the button, the card then says why.

- **Only linked:** remove the links under **Linked** ([remove a link](/hilfe/finanzen-eingangskorb-verknuepfen#loesen)). Then the source can be disconnected.
- **Booked, even reversed:** the source stays connected. It is part of the proof of your entries. Suggestions you do not want you ignore one by one.

Open conflicts do not stop disconnecting.

## Connecting again {#wieder-anschliessen}

On the card of the disconnected source, tap **Connect again**. The wizard opens at the cutoff, filled with the previous one. You can choose another. **Later** and **Not now** work as when connecting the first time.

After **Connect**, the treasury reads every entry of the source once more at the next fetch:

- Suggestions with the reason **source disconnected** from the new cutoff on stand under **Open** again.
- Except entries the source has replaced or reversed meanwhile.
- Entries before the cutoff stand under **Ignored** with “before the cutoff”.
- What you ignored yourself stays ignored.
- Nothing comes twice.
- If a suggestion was deleted already because its period ran out, it comes as a new suggestion.

## Reconciliation {#abstimmung}

In the [reconciliation](/hilfe/finanzen-abstimmung#stoerungen) a disconnected source shows **disconnected since …**. The treasury does not ask it. So the result then never says that the treasury and the sources match, even if everything else fits. Once it is connected again, the next reconciliation checks it too. If it stays disconnected, this stays so. If a state with a disconnected source is recorded, the audit report lists it as “not checked” ([Recording the reconciliation](/hilfe/finanzen-abstimmung-festhalten#bericht)).
