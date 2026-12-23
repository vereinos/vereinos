import { mkdirSync, readFileSync, rmSync } from 'node:fs';
import path from 'node:path';
import AxeBuilder from '@axe-core/playwright';
import { test as base, errors, type BrowserContext, type Page, type Request, type TestInfo } from '@playwright/test';
import { allow } from '../allow.ts';
import { baseURL, env } from './env.ts';
import { flowOf, viewOf } from './flow.ts';
import { clean, runSecrets } from './redact.ts';
import { FINDINGS, FINDINGS_ERROR, KNOWN_FIXED, allowance, axeReason, type Finding, type Kind, type RunData } from './findings.ts';
import { SHOT_FOLDERS, Shots, folderFor, isBelow } from './shots.ts';

/** WCAG 2.2 AA as in the manual checks of the module jobs. */
export const AXE_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

/** At most this long a check waits for animations before its screenshot and axe. */
export const ANIMATION_WAIT_MS = 1_000;

/** Minimum size of a control in px (UI criteria of the factory), checked on the mobile projects. */
export const MIN_TARGET = 48;

interface Target {
  what: string;
  width: number;
  height: number;
}

/**
 * The visible controls of the page smaller than min px in width or height,
 * including those in open shadow roots (the top bar). Left out are inline
 * links in running text (WCAG 2.5.8 exempts them) and visually hidden
 * controls without a label: a box of at most 4 px, such as a skip link until
 * it has the focus, or opacity 0 with a box of at most 16 px in one
 * direction, such as the input textarea of xterm. A control that is revealed
 * on hover or focus and has a larger box still counts while invisible; flows
 * check it in its visible state.
 * Measured instead of the control itself: the label of a checkbox or radio
 * button (a click on it works the field), and for a stretched link (a
 * ::before or ::after with position absolute) the box it stretches over.
 * Runs in the page, so it uses nothing from outside.
 */
function smallTargets(min: number): Target[] {
  const sel =
    'button, a[href], input:not([type=hidden]), select, textarea, summary, [role=button], [role=tab], [role=menuitem], [role=checkbox], [role=switch], [role=radio], [role=link]';
  const found: Target[] = [];
  const seen = new Set<Element>();
  const describe = (el: Element, host: string): string => {
    const name = (el.getAttribute('aria-label') ?? (el.textContent ?? '').trim()).replace(/\s+/g, ' ').slice(0, 40);
    const cls = el.classList.length > 0 ? '.' + [...el.classList].slice(0, 2).join('.') : '';
    return host + el.tagName.toLowerCase() + cls + (name ? ' „' + name + '“' : '');
  };
  const labelOf = (el: Element): Element | null =>
    (el instanceof HTMLInputElement ? el.labels?.[0] : undefined) ?? el.closest('label');
  const stretched = (el: Element, style: CSSStyleDeclaration): Element | null => {
    if (el.tagName !== 'A' || !(el instanceof HTMLElement)) return null;
    for (const pseudo of ['::before', '::after']) {
      const p = getComputedStyle(el, pseudo);
      if (p.position === 'absolute' && p.content !== 'none' && p.content !== 'normal') {
        return style.position === 'static' ? el.offsetParent : el;
      }
    }
    return null;
  };
  const visit = (root: Document | ShadowRoot, host: string): void => {
    for (const el of root.querySelectorAll(sel)) {
      const style = getComputedStyle(el);
      if (style.visibility === 'hidden' || style.display === 'none') continue;
      let box: Element = el;
      let r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) continue;
      if (el.tagName === 'A' && style.display === 'inline' && el.parentElement) {
        const own = (el.textContent ?? '').trim().length;
        if ((el.parentElement.textContent ?? '').trim().length > own) continue;
      }
      const choice = el instanceof HTMLInputElement && (el.type === 'checkbox' || el.type === 'radio');
      const tiny = (n: number): boolean => r.width <= n || r.height <= n;
      const hidden = tiny(4) || (style.opacity === '0' && tiny(16));
      const label = choice || hidden ? labelOf(el) : null;
      if (label) box = label;
      else if (hidden) continue;
      else box = stretched(el, style) ?? el;
      if (box !== el) r = box.getBoundingClientRect();
      if (seen.has(box)) continue;
      seen.add(box);
      if (r.width < min || r.height < min) {
        found.push({ what: describe(box, host), width: Math.round(r.width), height: Math.round(r.height) });
      }
    }
    for (const el of root.querySelectorAll('*')) {
      if (el.shadowRoot) visit(el.shadowRoot, host + el.tagName.toLowerCase() + ' › ');
    }
  };
  visit(document, '');
  return found;
}

interface Pending {
  kind: Kind;
  page: string;
  detail: string;
}

interface CspReport {
  directive: string;
  blocked: string;
  source: string;
  line: number;
}

function pathOf(url: string): string {
  try {
    const u = new URL(url);
    return u.pathname + u.search;
  } catch {
    return url;
  }
}

let folders: unknown;

/**
 * The screenshot folder of the test, as the reporter laid them out for all
 * tests at the start (src/shots.ts); without it (another reporter) the slug
 * of its title. Only a file that could be read is kept, so a failed read is
 * tried again at the next test.
 */
function folderOf(info: TestInfo): string {
  if (folders === undefined) {
    try {
      folders = JSON.parse(readFileSync(path.join(env.out, SHOT_FOLDERS), 'utf8')) as unknown;
    } catch {
      // Not cached: the next test reads the file again.
    }
  }
  return folderFor(folders, info.testId, info.title);
}

/**
 * Watches one page and checks it at every step: what the browser reports
 * (CSP, console errors, uncaught errors, answers ≥ 500, failed requests)
 * is collected all the time and lands at the next check together with
 * axe, horizontal scrolling and a screenshot.
 */
export class Vos {
  readonly data: RunData;
  private pending: Pending[] = [];
  private lastStep = 'Start';
  private lastShot: string | undefined;
  private readonly shots: Shots;
  private seen = new Set<string>();
  /** The flow switched the network off on purpose (offline()). */
  private wentOffline = false;
  /** Error answers the flow provokes on purpose (expectAnswer()). */
  private expected: { path: string; status: number }[] = [];
  /** Requests of the page still running, for the idle hint of check(). */
  private open = new Set<Request>();

  constructor(
    private readonly page: Page,
    private readonly info: TestInfo,
  ) {
    this.data = { findings: [], hints: [], allowed: [], screenshots: [], selftest: false };
    this.shots = new Shots(flowOf(info.file), viewOf(info.project.name), folderOf(info));
    // Only the last attempt counts: a retry starts from an empty folder.
    const dir = path.join(env.out, this.shots.dir);
    if (!isBelow(path.join(env.out, 'screenshots'), dir)) throw new Error(`screenshot folder outside the output: ${dir}`);
    rmSync(dir, { recursive: true, force: true });
    mkdirSync(dir, { recursive: true });
  }

  /**
   * Switches the network of the page off or on, as a flow without network
   * needs it. From then on requests that fail because of it
   * (net::ERR_INTERNET_DISCONNECTED) and their console lines are no findings
   * in this flow; everything else still is.
   */
  async offline(on: boolean): Promise<void> {
    if (on) this.wentOffline = true;
    await this.page.context().setOffline(on);
  }

  private disconnected(text: string): boolean {
    return this.wentOffline && text.includes('net::ERR_INTERNET_DISCONNECTED');
  }

  /**
   * Declares an error answer of the server that the flow provokes on
   * purpose, such as 503 supervisor_off of a core without supervisor: it
   * is no finding, neither as HTTP answer nor as the console line Chromium
   * writes for it. Only this path (with query) and this status.
   */
  expectAnswer(path: string, status: number): void {
    this.expected.push({ path, status });
  }

  private isExpected(url: string, status: number): boolean {
    const p = pathOf(url);
    return this.expected.some((e) => e.path === p && e.status === status);
  }

  /** The console line of Chromium for an answer the flow expects. */
  private expectedLoad(text: string, url: string | undefined): boolean {
    const m = /^Failed to load resource: the server responded with a status of (\d+)/.exec(text);
    return m !== null && url !== undefined && this.isExpected(url, Number(m[1]));
  }

  /** The self-test expects its findings; they do not fail the run. */
  expectFindings(): void {
    this.data.selftest = true;
  }

  async watch(context: BrowserContext): Promise<void> {
    await context.exposeBinding('__vosCsp', (src, r: CspReport) => {
      const where = r.source ? ` (${pathOf(r.source)}:${r.line})` : '';
      this.note('csp', src.page.url(), `${r.directive} blockiert ${r.blocked || 'inline'}${where}`);
    });
    // On the window, not the document: a pop-up that loads a page of the
    // same origin (window.open, the blob: of a page to print) keeps the
    // window of its first about:blank, where alone this script ran; a
    // listener on that first document would never hear the page. The
    // binding is looked up at the violation, when it surely exists.
    await context.addInitScript(() => {
      window.addEventListener('securitypolicyviolation', (e) => {
        const report = (window as unknown as { __vosCsp: (r: unknown) => Promise<void> }).__vosCsp;
        void report({ directive: e.effectiveDirective, blocked: e.blockedURI, source: e.sourceFile, line: e.lineNumber });
      });
    });
    const page = this.page;
    this.listen(page);
    page.on('request', (req) => this.open.add(req));
    page.on('requestfinished', (req) => this.open.delete(req));
    page.on('response', (resp) => {
      const req = resp.request();
      if (resp.status() >= 500 && !this.isExpected(resp.url(), resp.status())) {
        this.note('http', page.url(), `${req.method()} ${pathOf(resp.url())}: ${resp.status()}`);
      }
      if (!this.data.csp && req.isNavigationRequest() && new URL(resp.url()).origin === new URL(this.baseOrigin()).origin) {
        // Claimed before the headers come, so a second navigation does not take its place.
        const csp: string[] = [];
        this.data.csp = csp;
        // Each header on its own: a value may hold commas.
        void resp.headersArray().then(
          (hs) => csp.push(...hs.filter((h) => h.name.toLowerCase() === 'content-security-policy').map((h) => h.value)),
          () => undefined,
        );
      }
    });
    page.on('requestfailed', (req) => {
      this.open.delete(req);
      const err = req.failure()?.errorText ?? '';
      // CSP blocks are reported above; ERR_ABORTED is the browser itself
      // dropping a request it no longer needs (navigation, cancelled fetch).
      if (err === 'net::ERR_BLOCKED_BY_CSP' || err === 'net::ERR_ABORTED' || this.disconnected(err)) return;
      this.note('http', page.url(), `${req.method()} ${pathOf(req.url())}: ${err}`);
    });
  }

  /** Console errors and uncaught errors of page; CSP violations come through the context (watch). */
  private listen(page: Page): void {
    page.on('console', (msg) => {
      if (msg.type() !== 'error') return;
      // Chromium also logs every CSP violation; securitypolicyviolation
      // reports it already, with the directive.
      if (/Content Security Policy/.test(msg.text())) return;
      if (this.disconnected(msg.text())) return;
      const loc = msg.location();
      if (this.expectedLoad(msg.text(), loc.url)) return;
      const where = loc.url ? ` (${pathOf(loc.url)}:${loc.lineNumber})` : '';
      this.note('console', page.url(), clean(msg.text(), runSecrets()) + where);
    });
    page.on('pageerror', (err) => this.note('pageerror', page.url(), clean(err.stack ?? err.message, runSecrets())));
  }

  /**
   * Watches a second window of the flow, such as a page to print in a
   * pop-up: its console errors and uncaught errors are findings at the
   * next check like those of the page. Its CSP violations come through the
   * context already.
   */
  watchWindow(win: Page): void {
    this.listen(win);
  }

  /**
   * Checks a second window (watchWindow) as it is now: its screenshot in
   * the folder of the test, with what the browser reported until then. No
   * axe and no overflow: it is a page to print, not one of the surface.
   */
  async checkWindow(win: Page, name: string): Promise<void> {
    this.lastStep = name;
    const shot = this.shots.next(name);
    await win.waitForLoadState('load');
    await win.evaluate(() => new Promise((r) => requestAnimationFrame(() => r(null))));
    await win.screenshot({ path: path.join(env.out, shot), fullPage: !this.info.project.use.hasTouch });
    this.data.screenshots.push(shot);
    this.lastShot = shot;
    this.flush(name, shot);
  }

  /**
   * Only a screenshot, for another part of a step that check() has already
   * checked as a whole. No axe: at any scroll position the fixed header may
   * cover half a control, which axe reports as a target that is too small.
   */
  async look(name: string): Promise<void> {
    const shot = this.shots.next(name);
    await this.shoot(shot);
    this.data.screenshots.push(shot);
  }

  private baseOrigin(): string {
    return this.data.selftest ? env.selftestURL : baseURL();
  }

  private note(kind: Kind, url: string, detail: string): void {
    this.pending.push({ kind, page: pathOf(url), detail });
  }

  private add(list: Finding[], f: Finding): void {
    // A finding of the same element (the top bar, say) on every page is one.
    const key = `${list === this.data.hints ? 'hint' : 'finding'}|${f.kind}|${f.detail}`;
    if (this.seen.has(key)) return;
    this.seen.add(key);
    // A known finding (web/e2e/allow.ts) is counted, but not reported.
    const known = list === this.data.findings && allowance(allow, f, env.module) !== undefined;
    (known ? this.data.allowed : list).push(f);
  }

  private flush(step: string, shot: string | undefined): void {
    for (const p of this.pending.splice(0)) this.add(this.data.findings, { ...p, step, screenshot: shot });
  }

  /**
   * The screenshot of the page at file. Chromium lifts the touch emulation
   * while it captures beyond the viewport (Playwright's full page and CDP
   * captureBeyondViewport alike): pointer: coarse turns fine for the shot,
   * and the phone layout of the app (desktop-only notice) would not show.
   * The touch projects therefore take the viewport only.
   */
  private async shoot(file: string): Promise<void> {
    await this.page.screenshot({ path: path.join(env.out, file), fullPage: !this.info.project.use.hasTouch });
  }

  /**
   * Runs axe on page: a serious or critical violation is a finding, any
   * other a hint, and so is what axe could not decide (contrast over an
   * image or a gradient, say): a person looks at the screenshot.
   */
  private async axe(page: Page, where: string, name: string, shot: string | undefined): Promise<void> {
    const axe = await new AxeBuilder({ page }).withTags(AXE_TAGS).analyze();
    for (const v of axe.violations) {
      const nodes = v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ');
      const f = { kind: 'axe' as const, page: where, detail: `${v.id} (${v.impact}): ${v.help} – ${nodes}` };
      const serious = v.impact === 'serious' || v.impact === 'critical';
      this.add(serious ? this.data.findings : this.data.hints, { ...f, step: name, screenshot: shot });
    }
    // One hint per reason, so report.md can count them by it.
    for (const v of axe.incomplete) {
      const byReason = new Map<string, string[]>();
      for (const n of v.nodes) {
        const reason = axeReason(n);
        byReason.set(reason, [...(byReason.get(reason) ?? []), n.target.join(' ')]);
      }
      for (const [reason, targets] of byReason) {
        const detail = `${v.id} (ungeprüft, ${reason}): ${v.help} – ${targets.slice(0, 3).join(', ')}`;
        this.add(this.data.hints, { kind: 'axe', page: where, detail, step: name, screenshot: shot });
      }
    }
  }

  /**
   * Runs axe on a second window (watchWindow) as it is now, for a page to
   * print that a person also reads on the screen; its findings go with
   * the last screenshot (checkWindow).
   */
  async axeWindow(win: Page, name: string): Promise<void> {
    await this.axe(win, pathOf(win.url()), name, this.lastShot);
  }

  /**
   * Waits for network idle. Running into the time limit is a hint (idle)
   * with the requests still open: a fetch whose body nobody reads keeps its
   * request open in Chromium, and every later check waits the full time.
   * waitForLoadState returns at once once the document was idle, so this
   * only shows when a request hangs before the page first settled. Other
   * errors (a closed page) stay silent.
   */
  private async settle(name: string, shot: string): Promise<void> {
    const start = Date.now();
    try {
      await this.page.waitForLoadState('networkidle');
    } catch (err) {
      if (!(err instanceof errors.TimeoutError)) return;
      const open = [...new Set([...this.open].map((r) => clean(`${r.method()} ${pathOf(r.url())}`, runSecrets(), 120)))]
        .slice(0, 3)
        .join(', ');
      const s = Math.round((Date.now() - start) / 1000);
      const detail = `Netzwerk nach ${s} s nicht ruhig; offen: ${open || '–'}`;
      this.add(this.data.hints, { kind: 'idle', page: pathOf(this.page.url()), detail, step: name, screenshot: shot });
    }
  }

  /**
   * Waits up to max ms for the animations and transitions of the page to
   * end and returns how long it waited (added to animation_ms). A colour
   * transition still running (the hover of the button just clicked) or a
   * dialog half faded in gives axe a colour in between: a contrast finding
   * only now and then, or "ungeprüft". Endless animations (a spinner) are
   * left out.
   */
  private async animations(max: number): Promise<number> {
    const ms = await this.page
      .evaluate(async (limit) => {
        const start = performance.now();
        const running = document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity);
        if (running.length === 0) return 0;
        await Promise.race([Promise.all(running.map((a) => a.finished.catch(() => null))), new Promise((r) => setTimeout(r, limit))]);
        return performance.now() - start;
      }, max)
      .catch(() => 0);
    this.data.animation_ms = (this.data.animation_ms ?? 0) + Math.round(ms);
    return ms;
  }

  /** Checks the page as it is now; name names the step in the report. */
  async check(name: string): Promise<void> {
    this.lastStep = name;
    const shot = this.shots.next(name);
    // Let a click settle: pending fetches, then a frame.
    await this.settle(name, shot);
    await this.page.evaluate(() => new Promise((r) => requestAnimationFrame(() => r(null))));
    const budget = ANIMATION_WAIT_MS - (await this.animations(ANIMATION_WAIT_MS));
    const where = pathOf(this.page.url());

    await this.shoot(shot);
    this.data.screenshots.push(shot);
    this.lastShot = shot;

    // The screenshot may have started a transition (a tooltip, say): the rest of the budget.
    if (budget > 0) await this.animations(budget);
    await this.axe(this.page, where, name, shot);
    // Controls under 48 px, on the touch projects only.
    if (this.info.project.use.hasTouch) {
      for (const tg of await this.page.evaluate(smallTargets, MIN_TARGET)) {
        const detail = `${tg.what}: ${tg.width} × ${tg.height} px (< ${MIN_TARGET} px)`;
        this.add(this.data.findings, { kind: 'target', page: where, detail, step: name, screenshot: shot });
      }
    }

    // A mobile browser zooms out to fit wide content, and innerWidth grows
    // with it; the width of the layout viewport (clientWidth) stays 360.
    const size = await this.page.evaluate(() => ({
      scroll: document.documentElement.scrollWidth,
      inner: Math.min(window.innerWidth, document.documentElement.clientWidth),
    }));
    if (size.scroll > size.inner) {
      const detail = `scrollWidth ${size.scroll} px > Viewport ${size.inner} px`;
      this.add(this.data.findings, { kind: 'overflow', page: where, detail, step: name, screenshot: shot });
    }
    this.flush(name, shot);
  }

  /** After the test: what came after the last check, a failed step. */
  async finish(): Promise<void> {
    const failed = this.info.status !== this.info.expectedStatus;
    let shot = this.lastShot;
    if (failed && !this.page.isClosed()) {
      const file = this.shots.failure();
      shot = file;
      await this.shoot(file).catch(() => (shot = undefined));
      if (shot) this.data.screenshots.push(shot);
    }
    this.flush(this.lastStep, shot);
    if (failed) {
      const fixed = this.info.expectedStatus === 'failed' && this.info.status === 'passed';
      const msg = fixed ? KNOWN_FIXED : (this.info.error?.message ?? 'Schritt fehlgeschlagen');
      this.data.findings.push({
        kind: 'step',
        page: this.page.isClosed() ? '' : pathOf(this.page.url()),
        step: `nach „${this.lastStep}“`,
        detail: clean(msg, runSecrets()),
        screenshot: shot,
      });
    }
    await this.info.attach(FINDINGS, { body: JSON.stringify(this.data), contentType: 'application/json' });
    const findings = this.data.findings.filter((f) => f.kind !== 'step');
    if (!this.data.selftest && !failed && findings.length > 0) {
      throw new Error(`${findings.length} ${FINDINGS_ERROR}`);
    }
  }
}

export const test = base.extend<{ vos: Vos }>({
  vos: async ({ page, context }, use, info) => {
    const vos = new Vos(page, info);
    await vos.watch(context);
    await use(vos);
    await vos.finish();
  },
});

export { expect } from '@playwright/test';
