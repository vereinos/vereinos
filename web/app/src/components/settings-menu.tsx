import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Settings as SettingsIcon, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { LANGUAGES } from '@/i18n';
import { COLOR_SCHEMES } from '@/lib/settings';
import { useSettings } from '@/lib/settings-context';
import { navIndicatorClass, navItemClass } from './nav-styles';

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';

/** Colour scheme and language, opened from the navigation bar or rail. */
export function SettingsMenu() {
  const { t } = useTranslation();
  const { settings, update } = useSettings();
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const titleId = useId();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    panelRef.current?.querySelector<HTMLInputElement>('input:checked')?.focus();

    const close = (returnFocus: boolean) => {
      setOpen(false);
      if (returnFocus) triggerRef.current?.focus();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close(true);
    };
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Node;
      if (!panelRef.current?.contains(target) && !triggerRef.current?.contains(target)) {
        close(false);
      }
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [open]);

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((o) => !o)}
        className={cn(navItemClass, open ? 'text-on-surface' : 'text-on-surface-variant')}
      >
        <span
          className={cn(
            navIndicatorClass,
            open ? 'bg-secondary-container text-on-secondary-container' : 'group-hover:bg-on-surface/8',
          )}
        >
          <SettingsIcon aria-hidden="true" className="size-6" />
        </span>
        <span className="text-label-medium">{t('nav.settings')}</span>
      </button>

      <div
        ref={panelRef}
        id={panelId}
        role="dialog"
        aria-labelledby={titleId}
        hidden={!open}
        className="fixed inset-x-2 bottom-22 z-30 max-h-[calc(100dvh-6rem)] overflow-y-auto rounded-extra-large bg-surface-container-high p-4 text-on-surface shadow-lg shadow-shadow/30 medium:inset-x-auto medium:bottom-4 medium:left-26 medium:w-80"
      >
        <div className="mb-2 flex items-center justify-between gap-2">
          <h2 id={titleId} className="text-title-large">
            {t('settings.title')}
          </h2>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('settings.close')}
            onClick={() => {
              setOpen(false);
              triggerRef.current?.focus();
            }}
          >
            <X aria-hidden="true" />
          </Button>
        </div>

        <fieldset className="mb-3">
          <legend className="mb-1 text-title-small text-on-surface-variant">
            {t('settings.scheme.label')}
          </legend>
          {COLOR_SCHEMES.map((scheme) => (
            <label key={scheme} className={optionClass}>
              <input
                type="radio"
                name="vos-scheme"
                value={scheme}
                checked={settings.scheme === scheme}
                onChange={() => update({ scheme })}
                className="size-5 accent-primary"
              />
              {t(`settings.scheme.${scheme}`)}
            </label>
          ))}
        </fieldset>

        <fieldset>
          <legend className="mb-1 text-title-small text-on-surface-variant">
            {t('settings.language.label')}
          </legend>
          {LANGUAGES.map((language) => (
            <label key={language} lang={language} className={optionClass}>
              <input
                type="radio"
                name="vos-language"
                value={language}
                checked={settings.language === language}
                onChange={() => update({ language })}
                className="size-5 accent-primary"
              />
              {t(`language.${language}`)}
            </label>
          ))}
        </fieldset>
      </div>
    </>
  );
}
