import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { ArrowDown, ArrowUp } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Tooltip } from '@vereinos/ui/components/tooltip';
import { cn } from '@vereinos/ui/lib/utils';
import { deskText, saveTiles, type Tile, type TileData, type TileSetting } from '@/lib/desk';
import { HELP_PATH } from '@/lib/help';
import { Dialog } from './dialog';
import { DeskLink } from './desk-items';
import { DeskSection } from './desk-section';
import { wrapButtonClass } from './wrap-button';

const tileClass =
  'flex min-h-24 flex-col gap-1 rounded-medium bg-surface-container p-4 text-on-surface hover:bg-surface-container-high focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

interface DeskTilesProps {
  /** undefined while the modules load, null if they could not be loaded. */
  tiles: Tile[] | null | undefined;
  unavailable: boolean;
  /** Takes what the core stored after a save. */
  onSaved: (settings: TileSetting[]) => void;
}

/**
 * The tiles of the account: the modules it may see, in its own order,
 * without the hidden ones. "Customize tiles" opens a dialog to hide and
 * move them with buttons (no dragging needed).
 */
export function DeskTiles({ tiles, unavailable, onSaved }: DeskTilesProps) {
  const { t, i18n } = useTranslation();
  const [editing, setEditing] = useState(false);
  const tr = (k: string) => t(k);
  const visible = tiles?.filter((tile) => !tile.hidden) ?? [];

  let body;
  if (tiles === undefined) {
    body = <p className="text-body-large text-on-surface-variant">{t('desk.loading')}</p>;
  } else if (tiles === null) {
    body = <p className="text-body-large text-on-surface-variant">{t('desk.tiles.error')}</p>;
  } else if (tiles.length === 0) {
    body = (
      <div className="flex flex-col items-start gap-3">
        <p className="text-body-large text-on-surface-variant">{t('desk.tiles.empty')}</p>
        <Button asChild variant="outline" className={wrapButtonClass}>
          <Link to={HELP_PATH}>{t('desk.tiles.toHelp')}</Link>
        </Button>
      </div>
    );
  } else if (visible.length === 0) {
    body = <p className="text-body-large text-on-surface-variant">{t('desk.tiles.allHidden')}</p>;
  } else {
    body = (
      <ul className="grid grid-cols-1 gap-3 medium:grid-cols-2 expanded:grid-cols-3">
        {visible.map((tile) => (
          <li key={tile.id} className="flex flex-col" data-tile={tile.id}>
            {tile.data ? (
              <TileWithData tile={tile} data={tile.data} />
            ) : (
              <a href={tile.url} className={tileClass}>
                <span className="text-title-medium wrap-anywhere">{tile.name}</span>
                {tile.count !== undefined && (
                  <span className="text-label-large text-primary">{t('desk.tiles.count', { count: tile.count })}</span>
                )}
                {tile.text && (
                  <span className="text-body-medium text-on-surface-variant wrap-anywhere">{deskText(tile.text, i18n.language, tr)}</span>
                )}
              </a>
            )}
          </li>
        ))}
      </ul>
    );
  }

  return (
    <DeskSection
      id="desk-tiles"
      title={t('desk.tiles.title')}
      unavailable={unavailable}
      className="medium:col-span-2"
      action={
        tiles && tiles.length > 0 ? (
          <Button variant="outline" className={wrapButtonClass} onClick={() => setEditing(true)}>
            {t('desk.tiles.customize')}
          </Button>
        ) : undefined
      }
    >
      {body}
      {tiles && tiles.length > 0 && (
        <Dialog open={editing} title={t('desk.tiles.customize')} onClose={() => setEditing(false)}>
          <TileEditor
            tiles={tiles}
            onCancel={() => setEditing(false)}
            onSaved={(s) => {
              onSaved(s);
              setEditing(false);
            }}
          />
        </Dialog>
      )}
    </DeskSection>
  );
}

/** Links inside a list tile: at least 48 px high, a row link as wide as its row, so they are easy to hit on a phone. */
const rowLinkClass =
  'flex min-h-12 w-full items-center rounded-small text-body-large text-primary underline-offset-4 wrap-anywhere hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';
const nameLinkClass =
  'inline-flex min-h-12 items-center self-start rounded-small text-title-medium underline-offset-4 wrap-anywhere hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * A tile with the data its module sent: a number with its label, a list
 * whose rows are links of their own (so no link inside a link), or the
 * next appointment. Texts are shown as text only.
 */
function TileWithData({ tile, data }: { tile: Tile; data: TileData }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const tr = (k: string) => t(k);
  const title = deskText(data.title, lang, tr);

  if (data.kind === 'count') {
    const number = new Intl.NumberFormat(lang).format(data.count);
    return (
      <DeskLink href={data.url} className={tileClass} aria-label={t('desk.tiles.countLabel', { name: tile.name, number, title })}>
        <span className="text-title-medium wrap-anywhere">{tile.name}</span>
        <span className="text-display-small text-primary">{number}</span>
        <span className="text-body-medium text-on-surface-variant wrap-anywhere">{title}</span>
      </DeskLink>
    );
  }
  if (data.kind === 'event') {
    const when = eventTime(data.at, new Date(), lang, (k, o) => t(k, o));
    return (
      <DeskLink href={data.url} className={tileClass} aria-label={t('desk.tiles.eventLabel', { name: tile.name, title, when })}>
        <span className="text-title-medium wrap-anywhere">{tile.name}</span>
        <span className="text-label-medium text-on-surface-variant">{t('desk.tiles.nextEvent')}</span>
        <span className="text-title-small wrap-anywhere">{title}</span>
        <time dateTime={data.at.toISOString()} className="text-label-large text-primary">
          {when}
        </time>
      </DeskLink>
    );
  }
  return (
    <div className="flex min-h-24 flex-col gap-1 rounded-medium bg-surface-container p-4 text-on-surface">
      {data.url ? (
        <DeskLink href={data.url} className={nameLinkClass}>
          <span>{tile.name}</span>
        </DeskLink>
      ) : (
        <span className="inline-flex min-h-12 items-center text-title-medium wrap-anywhere">{tile.name}</span>
      )}
      {title && <p className="text-body-medium text-on-surface-variant wrap-anywhere">{title}</p>}
      <ul className="flex flex-col" aria-label={t('desk.tiles.rowsLabel', { name: tile.name })}>
        {data.rows.map((row, i) => (
          <li key={i} className="flex min-h-12 items-center">
            {row.url ? (
              <DeskLink href={row.url} className={rowLinkClass}>
                {deskText(row.title, lang, tr)}
              </DeskLink>
            ) : (
              <span className="text-body-large wrap-anywhere">{deskText(row.title, lang, tr)}</span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Same calendar day in the zone of the browser (the same zone the desk sends to the core, see timeZone in lib/desk). */
const sameDay = (a: Date, b: Date) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();

/**
 * When an appointment is, in the zone of the browser: "today" or
 * "tomorrow" with the time, the weekday within a week, else the date.
 */
export function eventTime(at: Date, now: Date, lang: string, t: (key: string, opts?: Record<string, string>) => string): string {
  const time = new Intl.DateTimeFormat(lang, { timeStyle: 'short' }).format(at);
  if (sameDay(at, now)) return t('desk.tiles.eventToday', { time });
  const tomorrow = new Date(now);
  tomorrow.setDate(now.getDate() + 1);
  if (sameDay(at, tomorrow)) return t('desk.tiles.eventTomorrow', { time });
  const week = new Date(now);
  week.setDate(now.getDate() + 6);
  if (at > now && (at < week || sameDay(at, week))) {
    return new Intl.DateTimeFormat(lang, { weekday: 'long', hour: 'numeric', minute: '2-digit' }).format(at);
  }
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' }).format(at);
}

/** The list in the dialog; it works on a copy until "Save". */
function TileEditor({ tiles, onCancel, onSaved }: { tiles: Tile[]; onCancel: () => void; onSaved: (s: TileSetting[]) => void }) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Tile[]>(tiles);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [announce, setAnnounce] = useState('');
  // After a move the focus stays on the button that moved the tile.
  const [focus, setFocus] = useState<{ id: string; dir: 'up' | 'down' } | null>(null);
  const list = useRef<HTMLUListElement>(null);

  useEffect(() => {
    if (!focus) return;
    list.current?.querySelector<HTMLElement>(`[data-tile="${focus.id}"][data-move="${focus.dir}"]`)?.focus();
  }, [focus, draft]);

  function move(index: number, dir: 'up' | 'down') {
    const to = dir === 'up' ? index - 1 : index + 1;
    const tile = draft[index];
    if (!tile || to < 0 || to >= draft.length) return;
    const next = [...draft];
    next.splice(index, 1);
    next.splice(to, 0, tile);
    setDraft(next);
    setFocus({ id: tile.id, dir });
    setAnnounce(t('desk.tiles.moved', { name: tile.name, position: to + 1, total: next.length }));
  }

  async function save() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      onSaved(await saveTiles(draft.map(({ id, hidden }) => ({ id, hidden }))));
    } catch {
      setError(t('desk.tiles.saveError'));
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-medium text-on-surface-variant">{t('desk.tiles.dialogIntro')}</p>
      <ul ref={list} className="flex flex-col gap-1">
        {draft.map((tile, i) => (
          <li key={tile.id} className="flex flex-wrap items-center gap-x-2 rounded-small px-2 hover:bg-on-surface/8">
            <span className="min-w-0 flex-1 text-body-large wrap-anywhere">{tile.name}</span>
            <label className="flex min-h-12 items-center gap-2 text-body-medium">
              <input
                type="checkbox"
                role="switch"
                checked={!tile.hidden}
                aria-label={t('desk.tiles.showName', { name: tile.name })}
                onChange={() => setDraft((d) => d.map((x) => (x.id === tile.id ? { ...x, hidden: !x.hidden } : x)))}
                className="size-5 accent-primary"
              />
              {t('desk.tiles.show')}
            </label>
            <MoveButton tile={tile} dir="up" disabled={i === 0} onClick={() => move(i, 'up')} />
            <MoveButton tile={tile} dir="down" disabled={i === draft.length - 1} onClick={() => move(i, 'down')} />
          </li>
        ))}
      </ul>
      <div aria-live="polite" className="sr-only">
        {announce}
      </div>
      <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onCancel}>
          {t('desk.tiles.cancel')}
        </Button>
        <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void save()}>
          {t('desk.tiles.save')}
        </Button>
      </div>
    </div>
  );
}

function MoveButton({ tile, dir, disabled, onClick }: { tile: Tile; dir: 'up' | 'down'; disabled: boolean; onClick: () => void }) {
  const { t } = useTranslation();
  const Icon = dir === 'up' ? ArrowUp : ArrowDown;
  return (
    <Tooltip mode="label">
      <Button
        variant="ghost"
        size="icon"
        data-tile={tile.id}
        data-move={dir}
        // Stays focusable at the end of the list, so the focus is not lost.
        aria-disabled={disabled || undefined}
        aria-label={t(dir === 'up' ? 'desk.tiles.upName' : 'desk.tiles.downName', { name: tile.name })}
        className={cn(disabled && 'opacity-38')}
        onClick={() => {
          if (!disabled) onClick();
        }}
      >
        <Icon aria-hidden="true" />
      </Button>
    </Tooltip>
  );
}
