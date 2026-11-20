// The mark of the follow-up wizard of a harvest ("Wie geht es weiter?")
// in sessionStorage: "pending" after the finish and after "Später",
// "done" after "Übernehmen" or "Jetzt nicht". Only the ID of the harvest,
// no data of the server; gone with the tab.
const KEY = 'imkerei.harvestFollowUp.';

export type FollowUpMark = 'pending' | 'done';

export function writeFollowUp(harvestId: string, mark: FollowUpMark) {
  try {
    sessionStorage.setItem(KEY + harvestId, mark);
  } catch {
    // Without storage the wizard simply does not come back.
  }
}

/** Whether the wizard is still to be offered for this harvest. */
export function offeredFollowUp(harvestId: string): boolean {
  try {
    return sessionStorage.getItem(KEY + harvestId) === 'pending';
  } catch {
    return false;
  }
}

/** After "Ernte abschließen": offer the wizard for this harvest. */
export function offerFollowUp(harvestId: string) {
  writeFollowUp(harvestId, 'pending');
}
