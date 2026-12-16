import { type FormEvent, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { keys, useChange } from '@/api/hooks';
import { api } from '@/lib/api';
import { useOnline } from '@/lib/online';
import { type Template, TEMPLATES } from '@/types';
import { Choice } from './choice';
import { ChangeError } from './states';
import { focusFirstError } from './yes-no';

/**
 * The templates of categories: before the first (current null) the
 * choice of the four, each with a sentence; afterwards the template
 * applied and "Weitere Vorlage ergänzen". A template only adds what is
 * missing, which the note says. onDone gets "<n> Kategorien angelegt".
 */
export function TemplatePicker({ current, onDone }: { current: string | null; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const [choosing, setChoosing] = useState(current === null);
  const [template, setTemplate] = useState<Template | ''>('');
  const [error, setError] = useState<string | undefined>();
  const box = useRef<HTMLFormElement>(null);
  const more = useRef<HTMLButtonElement>(null);
  const apply = useChange((tpl: Template) => api.applyTemplate(tpl), [keys.settings, keys.categories, keys.overview]);
  const name = (tpl: string) => t(`categories.template.name.${tpl}`, { defaultValue: tpl });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (apply.isPending) return;
    if (!template) {
      setError(t('categories.template.missing'));
      focusFirstError(box.current);
      return;
    }
    apply.mutate(template, {
      onSuccess: (answer) => {
        setChoosing(false);
        setTemplate('');
        onDone(t('categories.template.done', { count: answer.created }));
        window.setTimeout(() => more.current?.focus(), 0);
      },
    });
  };

  return (
    <section aria-labelledby="template-title" className="flex flex-col gap-3">
      <h2 id="template-title" className="text-title-large">
        {t('categories.template.title')}
      </h2>
      {current !== null && <p className="text-body-large">{t('categories.template.applied', { name: name(current) })}</p>}
      {!choosing ? (
        <Button ref={more} variant="outline" className="self-start" onClick={() => setChoosing(true)}>
          {t('categories.template.more')}
        </Button>
      ) : (
        <form ref={box} noValidate onSubmit={submit} className="flex flex-col gap-3">
          <Choice
            legend={t('categories.template.choose')}
            options={TEMPLATES.map((tpl) => ({ value: tpl, label: name(tpl), hint: t(`categories.template.hint.${tpl}`) }))}
            value={template}
            onChange={(tpl) => {
              setTemplate(tpl);
              setError(undefined);
            }}
            error={error}
            hint={t('categories.template.keep')}
          />
          <ChangeError error={apply.error} />
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={apply.isPending || !online}>
              {t('categories.template.submit')}
            </Button>
            {current !== null && (
              <Button
                type="button"
                variant="ghost"
                disabled={apply.isPending}
                onClick={() => {
                  setChoosing(false);
                  apply.reset();
                }}
              >
                {t('action.cancel')}
              </Button>
            )}
          </div>
        </form>
      )}
    </section>
  );
}
