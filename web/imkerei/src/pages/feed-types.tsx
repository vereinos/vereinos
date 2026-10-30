// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// the management of one's own feed types (userFeedTypeSchema in
// packages/shared-schemas/src/actions/feeding.ts), archiving instead of
// deleting; in a native <dialog>, without Radix and sonner.
import { zodResolver } from '@hookform/resolvers/zod';
import { Archive, ArchiveRestore, Pencil, Plus, Trash2 } from 'lucide-react';
import { useId, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useCreateFeedType, useDeleteFeedType, useOwnFeedTypes, useUpdateFeedType } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field, selectClass } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading, MutationError, statusOf } from '@/components/states';
import { formatNumber } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import {
  FEED_FORMS,
  type FeedForm,
  LIQUID_FEED_FORMS,
  MAX_FEED_DENSITY,
  MAX_FEED_LABEL,
  type UserFeedType,
  type UserFeedTypeInput,
} from '@/types';

/** A decimal with a point or a comma, as people type it. */
const DECIMAL = /^\d+(?:[.,]\d+)?$/;
const decimal = (v: string) => Number(v.trim().replace(',', '.'));
const hasDensity = (form: FeedForm) => LIQUID_FEED_FORMS.includes(form);

// The rules of the server (internal/api/feed_types.go).
const schema = z
  .object({
    label: z.string(),
    form: z.enum(FEED_FORMS),
    sugarContent: z.string(),
    density: z.string(),
  })
  .superRefine((v, ctx) => {
    const issue = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message });
    const label = v.label.trim();
    if (label === '') issue('label', 'validation.required');
    else if ([...label].length > MAX_FEED_LABEL) issue('label', 'validation.tooLong');
    const sugar = v.sugarContent.trim();
    if (!DECIMAL.test(sugar) || decimal(sugar) > 100) issue('sugarContent', 'validation.sugar');
    const density = v.density.trim();
    if (hasDensity(v.form) && density !== '') {
      const d = decimal(density);
      if (!DECIMAL.test(density) || !(d > 0) || d > MAX_FEED_DENSITY) issue('density', 'validation.density');
    }
  });

type Values = z.infer<typeof schema>;

function defaults(initial: UserFeedType | undefined, lang: string): Values {
  const num = (n: number) => new Intl.NumberFormat(lang, { useGrouping: false, maximumFractionDigits: 3 }).format(n);
  return {
    label: initial?.label ?? '',
    form: initial?.form ?? 'SYRUP',
    sugarContent: initial ? num(initial.sugarContent) : '',
    density: initial?.density != null ? num(initial.density) : '',
  };
}

/** Solid forms send density null, also when the field had a value before. */
function toInput(v: Values): UserFeedTypeInput {
  const density = v.density.trim();
  return {
    label: v.label.trim(),
    form: v.form,
    sugarContent: decimal(v.sugarContent),
    density: hasDensity(v.form) && density !== '' ? decimal(density) : null,
  };
}

function FeedTypeForm({
  initial,
  busy,
  error,
  onSave,
  onClose,
}: {
  initial?: UserFeedType;
  busy: boolean;
  error: unknown;
  onSave: (input: UserFeedTypeInput, onConflict: () => void) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const offline = useOfflineReason();
  const {
    register,
    watch,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: defaults(initial, i18n.language) });
  const form = watch('form');

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        void handleSubmit((v) =>
          onSave(toInput(v), () => setError('label', { type: 'server', message: 'feedTypes.duplicate' }, { shouldFocus: true })),
        )(e);
      }}
    >
      <Field label={t('feedTypes.field.label')} error={errors.label}>
        <Input autoComplete="off" maxLength={MAX_FEED_LABEL} {...register('label')} />
      </Field>
      <Field label={t('feedTypes.field.form')}>
        <select className={selectClass()} {...register('form')}>
          {FEED_FORMS.map((f) => (
            <option key={f} value={f}>
              {t(`feedForm.${f}`)}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t('feedTypes.field.sugarContent')} hint={t('feedTypes.field.sugarContentHint')} error={errors.sugarContent}>
        <Input inputMode="decimal" autoComplete="off" {...register('sugarContent')} />
      </Field>
      {hasDensity(form) && (
        <Field label={t('feedTypes.field.density')} hint={t('feedTypes.field.densityHint')} error={errors.density}>
          <Input inputMode="decimal" autoComplete="off" {...register('density')} />
        </Field>
      )}
      {/* A taken name shows at the field; everything else here. */}
      {statusOf(error) !== 409 && <MutationError error={error} />}
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={busy || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
      </div>
    </form>
  );
}

/** One feed type: name, form, sugar, density (or solid) and, when allowed, its buttons. */
function FeedTypeItem({
  feedType: f,
  canEdit,
  busy,
  offline,
  onEdit,
  onArchive,
  onDelete,
}: {
  feedType: UserFeedType;
  canEdit: boolean;
  busy: boolean;
  offline: { online: boolean; describedBy?: string };
  onEdit: () => void;
  onArchive: () => void;
  onDelete: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const off = busy || !offline.online;
  const parts = [
    t(`feedForm.${f.form}`, { defaultValue: f.form }),
    t('feedTypes.sugar', { value: formatNumber(f.sugarContent, lang) }),
    f.density === null ? t('feedTypes.solid') : t('feedTypes.density', { value: formatNumber(f.density, lang, 3) }),
  ];
  const archiveLabel = t(f.archived ? 'feedTypes.restore' : 'feedTypes.archive', { name: f.label });
  return (
    <li className="bg-surface-container-low flex flex-wrap items-center justify-between gap-2 rounded-large px-4 py-3">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-body-large break-words">{f.label}</span>
        <span className="text-body-medium text-on-surface-variant break-words">{parts.join(' · ')}</span>
      </div>
      {canEdit && (
        <div className="flex flex-wrap gap-1">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('feedTypes.edit', { name: f.label })}
            title={t('feedTypes.edit', { name: f.label })}
            onClick={onEdit}
          >
            <Pencil aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={archiveLabel}
            title={archiveLabel}
            onClick={onArchive}
            disabled={off}
            aria-describedby={offline.describedBy}
          >
            {f.archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('feedTypes.delete', { name: f.label })}
            title={t('feedTypes.delete', { name: f.label })}
            onClick={onDelete}
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
          >
            <Trash2 aria-hidden="true" />
          </Button>
        </div>
      )}
    </li>
  );
}

type Editing = { feedType?: UserFeedType } | null;

export function FeedTypesPage() {
  const { t } = useTranslation();
  const titleId = useId();
  const query = useOwnFeedTypes();
  const create = useCreateFeedType();
  const update = useUpdateFeedType();
  const archive = useUpdateFeedType();
  const remove = useDeleteFeedType();
  // Feed types are the person's own: the right to write is enough, there is no apiary role.
  const { write } = usePermissions();
  // Without network the buttons of the list say why they are off.
  const offline = useOfflineReason();
  const [editing, setEditing] = useState<Editing>(null);
  const [deleting, setDeleting] = useState<UserFeedType | null>(null);

  const close = () => {
    setEditing(null);
    create.reset();
    update.reset();
  };
  const addButton = write && (
    <Button type="button" onClick={() => setEditing({})}>
      <Plus aria-hidden="true" />
      {t('feedTypes.create')}
    </Button>
  );

  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;
  const active = query.data.filter((f) => !f.archived);
  const archived = query.data.filter((f) => f.archived);
  const item = (f: UserFeedType) => (
    <FeedTypeItem
      key={f.id}
      feedType={f}
      canEdit={write}
      busy={archive.isPending}
      offline={offline}
      onEdit={() => setEditing({ feedType: f })}
      onArchive={() => archive.mutate({ id: f.id, input: { archived: !f.archived } })}
      onDelete={() => setDeleting(f)}
    />
  );
  const current = editing?.feedType;

  return (
    <>
      <PageHeader
        title={t('feedTypes.title')}
        crumbs={[{ label: t('nav.apiaries'), to: '/apiaries' }, { label: t('feedTypes.title') }]}
        actions={query.data.length > 0 && addButton}
      />
      {write && query.data.length > 0 && offline.reason}
      <MutationError error={archive.error ?? remove.error} />

      {query.data.length === 0 ? (
        <section className="bg-surface-container-low flex flex-col items-start gap-4 rounded-large p-6">
          <p className="text-body-large text-on-surface-variant">{t('feedTypes.empty')}</p>
          {addButton}
        </section>
      ) : (
        <>
          {active.length > 0 && (
            <ul className="flex flex-col gap-2" aria-label={t('feedTypes.listLabel')}>
              {active.map(item)}
            </ul>
          )}
          {archived.length > 0 && (
            <section className="flex flex-col gap-3" aria-labelledby={`${titleId}-archived`}>
              <h2 id={`${titleId}-archived`} className="text-title-large">
                {t('feedTypes.archivedTitle')}
              </h2>
              <p className="text-body-medium text-on-surface-variant">{t('feedTypes.archivedHint')}</p>
              <ul className="flex flex-col gap-2">{archived.map(item)}</ul>
            </section>
          )}
        </>
      )}

      {write && (
        <>
          <Modal open={editing !== null} labelledBy={`${titleId}-dialog`} onClose={close}>
            <h2 id={`${titleId}-dialog`} className="text-headline-small mb-4">
              {t(current ? 'feedTypes.editTitle' : 'feedTypes.createTitle')}
            </h2>
            <FeedTypeForm
              key={current?.id ?? 'new'}
              initial={current}
              busy={create.isPending || update.isPending}
              error={create.error ?? update.error}
              onClose={close}
              onSave={(input, onConflict) => {
                const handlers = {
                  onSuccess: close,
                  onError: (e: unknown) => {
                    if (statusOf(e) === 409) onConflict();
                  },
                };
                if (current) update.mutate({ id: current.id, input }, handlers);
                else create.mutate(input, handlers);
              }}
            />
          </Modal>
          <ConfirmDialog
            open={deleting !== null}
            title={t('feedTypes.deleteTitle', { name: deleting?.label ?? '' })}
            text={t('feedTypes.deleteText')}
            confirm={t('action.delete')}
            busy={remove.isPending}
            onCancel={() => setDeleting(null)}
            onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
          />
        </>
      )}
    </>
  );
}
