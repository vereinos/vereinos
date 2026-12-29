import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { saveWizard } from '@/lib/club';
import { deleteWizard as deleteExportWizard, EXPORT_SOURCE } from '@/lib/club-export';
import { deleteWizard as deleteImportWizard, IMPORT_SOURCE } from '@/lib/club-import';
import { deleteListWizard, listOfPath } from '@/lib/list-import';
import { useClubWizard } from '@/lib/club-wizard-context';
import { deskText, type DeskItem } from '@/lib/desk';
import { CONSENT_SOURCE, setPrompt } from '@/lib/inbox';
import { DeskLink } from './desk-items';
import { DeskSection } from './desk-section';
import { wrapButtonClass } from './wrap-button';

/** The source of the setup wizard of the club; its card has "Not now". */
export const SETUP_SOURCE = 'core.setup';

/** Where a dismissed assistant is found again, by source. */
const DISMISSED_NOTE: Record<string, string> = {
  [SETUP_SOURCE]: 'clubWizard.resume.dismissed',
  [CONSENT_SOURCE]: 'inbox.consent.dismissedDone',
  [EXPORT_SOURCE]: 'clubExport.dismissedDone',
  [IMPORT_SOURCE]: 'clubImport.dismissedDone',
};

/**
 * Open assistants: one card each, with "Continue". The setup wizard, the
 * consent of the inbox, the export and the import also have "Not now",
 * which hides them for good and says where they are found again
 * (Verwaltung → Verein; the menu; Verwaltung → Export; Verwaltung →
 * Import). Without entries and without a failed source the section is not
 * there.
 */
export function DeskWizards({ items, unavailable }: { items: DeskItem[]; unavailable: boolean }) {
  const { t } = useTranslation();
  const [dismissed, setDismissed] = useState<string[]>([]);
  const [noted, setNoted] = useState('');
  const noteRef = useRef<HTMLParagraphElement>(null);

  // The "Not now" button is gone: the focus goes to the note that replaces the card.
  useEffect(() => {
    if (noted) noteRef.current?.focus();
  }, [noted]);

  const shown = items.filter((i) => !dismissed.includes(`${i.source}/${i.id}`));
  return (
    <>
      {noted && (
        <p ref={noteRef} role="status" tabIndex={-1} className="text-body-large focus:outline-hidden medium:col-span-2">
          {t(noted)}
        </p>
      )}
      {(shown.length > 0 || unavailable) && (
        <DeskSection id="desk-wizards" title={t('desk.wizards.title')} unavailable={unavailable} className="medium:col-span-2">
          {shown.length > 0 && (
            <ul className="grid grid-cols-1 gap-3 medium:grid-cols-2">
              {shown.map((item) => (
                <li key={`${item.source}/${item.id}`} className="flex">
                  <WizardCard
                    item={item}
                    onDismissed={() => {
                      setDismissed((d) => [...d, `${item.source}/${item.id}`]);
                      setNoted(DISMISSED_NOTE[item.source] ?? '');
                    }}
                  />
                </li>
              ))}
            </ul>
          )}
        </DeskSection>
      )}
    </>
  );
}

function WizardCard({ item, onDismissed }: { item: DeskItem; onDismissed: () => void }) {
  const { t, i18n } = useTranslation();
  const { setWizard } = useClubWizard();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const tr = (k: string) => t(k);
  const titleId = `desk-wizard-${item.source}-${item.id}-title`;
  const setup = item.source === SETUP_SOURCE;
  const exporting = item.source === EXPORT_SOURCE;
  const importing = item.source === IMPORT_SOURCE;
  // The import has a card per list of a module besides the one of the member list.
  const list = importing ? listOfPath(item.url) : null;
  const dismissable = setup || exporting || importing || item.source === CONSENT_SOURCE;

  async function dismiss() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      if (setup) setWizard(await saveWizard({ state: 'dismissed', step: item.step?.done ?? 0 }));
      else if (exporting) await deleteExportWizard();
      else if (importing) await (list ? deleteListWizard(list) : deleteImportWizard());
      else await setPrompt('dismissed');
      onDismissed();
    } catch {
      setError(
        t(setup ? 'clubWizard.error' : exporting ? 'clubExport.error.generic' : importing ? 'clubImport.error.generic' : 'inbox.consent.error'),
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <article
      aria-labelledby={titleId}
      data-source={item.source}
      className="flex w-full flex-col items-start gap-3 rounded-medium bg-secondary-container p-4 text-on-secondary-container"
    >
      <h3 id={titleId} className="text-title-medium wrap-anywhere">
        {deskText(item.title, i18n.language, tr)}
      </h3>
      {item.text && <p className="text-body-large wrap-anywhere">{deskText(item.text, i18n.language, tr)}</p>}
      {item.step && (
        <p className="text-body-medium">{t('desk.wizards.progress', { done: item.step.done, total: item.step.total })}</p>
      )}
      <div className="flex max-w-full flex-wrap gap-2">
        <Button asChild className={wrapButtonClass}>
          <DeskLink href={item.url} aria-describedby={titleId}>
            {t('desk.wizards.continue')}
          </DeskLink>
        </Button>
        {dismissable && (
          <Button
            variant="ghost"
            className={wrapButtonClass}
            aria-disabled={busy || undefined}
            aria-describedby={titleId}
            onClick={() => void dismiss()}
          >
            {t('clubWizard.resume.notNow')}
          </Button>
        )}
      </div>
      <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </article>
  );
}
