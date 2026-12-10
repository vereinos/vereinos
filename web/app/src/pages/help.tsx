import { useEffect, useRef, useState, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { ArrowLeft } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { OFFERED } from '@/i18n';
import { ApiError } from '@/lib/auth';
import { getHelpPage, HELP_PATH, listHelp, type HelpPage as Page, type HelpSummary } from '@/lib/help';
import { useSettings } from '@/lib/settings-context';
import { wrapButtonClass } from '@/components/wrap-button';
import { Description } from '@/components/description';

type Load =
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'notFound' }
  | { state: 'list'; pages: HelpSummary[] }
  | { state: 'page'; page: Page };

const linkClass =
  'inline-flex min-h-12 items-center gap-2 rounded-small text-body-large text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

// The HTML of the core only has headings, paragraphs, lists, code, emphasis and links.
const articleClass = [
  'flex flex-col gap-4 text-body-large',
  '[&_h2]:mt-4 [&_h2]:scroll-mt-4 [&_h2]:text-title-large [&_h2]:focus:outline-hidden',
  '[&_ul]:list-disc [&_ol]:list-decimal [&_ul]:pl-6 [&_ol]:pl-6 [&_li]:mt-1 [&_li]:marker:text-on-surface-variant',
  '[&_strong]:font-semibold [&_em]:italic',
  '[&_code]:font-mono [&_code]:text-body-medium [&_pre]:max-w-full [&_pre]:overflow-x-auto [&_pre]:rounded-small [&_pre]:bg-surface-container-low [&_pre]:px-3 [&_pre]:py-2',
  '[&_pre]:focus-visible:outline-3 [&_pre]:focus-visible:outline-solid [&_pre]:focus-visible:outline-ring',
  '[&_a]:rounded-small [&_a]:text-primary [&_a]:underline [&_a]:underline-offset-4',
  '[&_a]:focus-visible:outline-3 [&_a]:focus-visible:outline-solid [&_a]:focus-visible:outline-offset-2 [&_a]:focus-visible:outline-ring',
].join(' ');

const SECTION = /^#([a-z0-9-]+)$/;

/**
 * The built-in help, outside the sign-in like the recovery page: it is
 * needed exactly when signing in does not work yet. /hilfe lists the
 * pages, /hilfe/:id shows one and jumps to the #section. This is the only
 * place that sets HTML: it comes from the core, rendered from embedded
 * Markdown without raw HTML.
 */
export function HelpPage() {
  const { id } = useParams();
  const { t, i18n } = useTranslation();
  // The core falls back to English per page; the article takes its lang from the answer.
  const lang = i18n.language;
  const { hash } = useLocation();
  const navigate = useNavigate();
  const { update } = useSettings();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const languageButtons = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    const request = id === undefined
      ? listHelp(lang, controller.signal).then((pages): Load => ({ state: 'list', pages }))
      : getHelpPage(id, lang, controller.signal).then((page): Load => ({ state: 'page', page }));
    request.then(
      (next) => {
        if (!controller.signal.aborted) setLoad(next);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        setLoad({ state: err instanceof ApiError && err.status === 404 ? 'notFound' : 'error' });
      },
    );
    return () => controller.abort();
  }, [id, lang, attempt]);

  const title = load.state === 'page' ? load.page.title : t('help.title');
  useEffect(() => {
    document.title = `${title} – ${t('app.name')}`;
  }, [title, t]);

  // A code block may scroll sideways (at 360 px most do): keyboard users
  // scroll it once it has the focus.
  useEffect(() => {
    for (const pre of body.current?.querySelectorAll('pre') ?? []) pre.tabIndex = 0;
  }, [load]);

  // Focus on the section of the link, else on the title, once the content is there.
  useEffect(() => {
    if (load.state === 'loading') return;
    // After a language change the focus stays on the language button.
    if (languageButtons.current?.contains(document.activeElement)) return;
    const m = SECTION.exec(hash);
    const target = m ? body.current?.querySelector<HTMLElement>(`[id="${m[1]}"]`) : null;
    if (target) {
      target.tabIndex = -1;
      target.scrollIntoView?.({ block: 'start' });
      target.focus({ preventScroll: true });
    } else {
      heading.current?.focus();
    }
  }, [load, hash]);

  // Links between help pages stay in the app instead of loading it anew.
  function onArticleClick(e: MouseEvent<HTMLElement>) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = (e.target as Element).closest('a');
    const href = a?.getAttribute('href') ?? '';
    if (a?.target) return;
    if (href.startsWith(`${HELP_PATH}/`)) {
      e.preventDefault();
      navigate(href);
    } else if (SECTION.test(href)) {
      e.preventDefault();
      navigate({ hash: href });
    }
  }

  return (
    <div className="min-h-dvh bg-background text-foreground">
      <header className="mx-auto flex w-full max-w-3xl flex-wrap items-center justify-between gap-x-4 px-4 pt-4">
        <p className="text-title-medium text-primary">{t('app.name')}</p>
        <div className="flex flex-wrap items-center gap-x-4">
          {/* Signed out there is no settings menu: the language is switched here. */}
          <span ref={languageButtons} className="contents">
            {OFFERED.filter((l) => l !== i18n.language).map((l, i) => (
              // Keys by position keep the same button, and with it the focus.
              <Button key={i} type="button" variant="ghost" lang={l} onClick={() => update({ language: l })}>
                {t(`language.${l}`, { lng: l })}
              </Button>
            ))}
          </span>
          <Link to="/" className={linkClass}>
            <ArrowLeft aria-hidden="true" className="size-5" />
            {t('help.back')}
          </Link>
        </div>
      </header>
      <main id="main" className="mx-auto flex w-full max-w-3xl flex-col gap-6 px-4 pt-4 pb-12">
        {load.state === 'page' ? (
          <article lang={load.page.lang} className="flex flex-col gap-4 break-words">
            <h1 ref={heading} tabIndex={-1} className="text-headline-small focus:outline-hidden medium:text-headline-medium">
              {load.page.title}
            </h1>
            <div ref={body} className={articleClass} onClick={onArticleClick} dangerouslySetInnerHTML={{ __html: load.page.html }} />
            <p>
              <Link to={HELP_PATH} className={linkClass}>
                {t('help.all')}
              </Link>
            </p>
          </article>
        ) : (
          <>
            <h1 ref={heading} tabIndex={-1} className="text-headline-small focus:outline-hidden medium:text-headline-medium">
              {t('help.title')}
            </h1>
            {load.state === 'loading' && (
              <p role="status" className="text-body-large">
                {t('help.loading')}
              </p>
            )}
            {load.state === 'error' && (
              <div className="flex flex-col items-start gap-3">
                <p role="alert" className="text-body-large">
                  {t('help.error')}
                </p>
                <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
                  {t('help.retry')}
                </Button>
              </div>
            )}
            {load.state === 'notFound' && (
              <div className="flex flex-col items-start gap-3">
                <p role="alert" className="text-body-large">
                  {t('help.notFound')}
                </p>
                <Link to={HELP_PATH} className={linkClass}>
                  {t('help.all')}
                </Link>
              </div>
            )}
            {load.state === 'list' && (
              <>
                <Description className="text-body-large text-on-surface-variant">{t('help.intro')}</Description>
                <ul className="flex flex-col gap-1">
                  {load.pages.map((p) => (
                    <li key={p.id}>
                      <Link to={`${HELP_PATH}/${p.id}`} className={linkClass}>
                        {p.title}
                      </Link>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </>
        )}
      </main>
    </div>
  );
}
