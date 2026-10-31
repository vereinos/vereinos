import { mkdirSync } from 'node:fs';
import path from 'node:path';
import AxeBuilder from '@axe-core/playwright';
import { test as base, type BrowserContext, type Page, type TestInfo } from '@playwright/test';
import { allow } from '../allow.ts';
import { env } from './env.ts';
import { flowOf } from './flow.ts';
import { FINDINGS, plain, type Finding, type Kind, type RunData } from './findings.ts';

/** WCAG 2.2 AA as in the manual checks of the module jobs. */
export const AXE_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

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

function slug(name: string): string {
  return (
    name
      .toLowerCase()
      .normalize('NFKD')
      .replace(/[̀-ͯ]/g, '')
      .replace(/ß/g, 'ss')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
      .slice(0, 48) || 'schritt'
  );
}

function allowed(f: Pending): boolean {
  return allow.some((a) => a.kind === f.kind && a.detail.test(f.detail) && (!a.page || a.page.test(f.page)));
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
  private n = 0;
  private lastStep = 'Start';
  private lastShot: string | undefined;
  private readonly dir: string;
  private readonly rel: string;
  private seen = new Set<string>();

  constructor(
    private readonly page: Page,
    private readonly info: TestInfo,
  ) {
    this.data = { findings: [], hints: [], screenshots: [], selftest: false };
    this.rel = path.posix.join('screenshots', flowOf(info.file), info.project.name);
    this.dir = path.join(env.out, this.rel);
    mkdirSync(this.dir, { recursive: true });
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
    await context.addInitScript(() => {
      const report = (window as unknown as { __vosCsp: (r: unknown) => void }).__vosCsp;
      document.addEventListener('securitypolicyviolation', (e) => {
        void report({ directive: e.effectiveDirective, blocked: e.blockedURI, source: e.sourceFile, line: e.lineNumber });
      });
    });
    const page = this.page;
    page.on('console', (msg) => {
      if (msg.type() !== 'error') return;
      // Chromium also logs every CSP violation; securitypolicyviolation
      // reports it already, with the directive.
      if (/Content Security Policy/.test(msg.text())) return;
      const loc = msg.location();
      const where = loc.url ? ` (${pathOf(loc.url)}:${loc.lineNumber})` : '';
      this.note('console', page.url(), plain(msg.text()) + where);
    });
    page.on('pageerror', (err) => this.note('pageerror', page.url(), plain(err.stack ?? err.message)));
    page.on('response', (resp) => {
      const req = resp.request();
      if (resp.status() >= 500) this.note('http', page.url(), `${req.method()} ${pathOf(resp.url())}: ${resp.status()}`);
      if (!this.data.csp && req.isNavigationRequest() && new URL(resp.url()).origin === new URL(this.baseOrigin()).origin) {
        this.data.csp = resp.headers()['content-security-policy'] ?? '';
      }
    });
    page.on('requestfailed', (req) => {
      const err = req.failure()?.errorText ?? '';
      // CSP blocks are reported above; ERR_ABORTED is the browser itself
      // dropping a request it no longer needs (navigation, cancelled fetch).
      if (err === 'net::ERR_BLOCKED_BY_CSP' || err === 'net::ERR_ABORTED') return;
      this.note('http', page.url(), `${req.method()} ${pathOf(req.url())}: ${err}`);
    });
  }

  private baseOrigin(): string {
    return this.data.selftest ? env.selftestURL : env.moduleURL;
  }

  private note(kind: Kind, url: string, detail: string): void {
    const f = { kind, page: pathOf(url), detail };
    if (!allowed(f)) this.pending.push(f);
  }

  private add(list: Finding[], f: Finding): void {
    // A finding of the same element (the top bar, say) on every page is one.
    const key = `${f.kind}|${f.detail}`;
    if (this.seen.has(key)) return;
    this.seen.add(key);
    list.push(f);
  }

  private flush(step: string, shot: string | undefined): void {
    for (const p of this.pending.splice(0)) this.add(this.data.findings, { ...p, step, screenshot: shot });
  }

  /** Checks the page as it is now; name names the step in the report. */
  async check(name: string): Promise<void> {
    this.n++;
    this.lastStep = name;
    const file = `${String(this.n).padStart(2, '0')}-${slug(name)}.png`;
    const shot = path.posix.join(this.rel, file);
    // Let a click settle: pending fetches, then a frame.
    await this.page.waitForLoadState('networkidle').catch(() => {});
    await this.page.evaluate(() => new Promise((r) => requestAnimationFrame(() => r(null))));
    const where = pathOf(this.page.url());

    await this.page.screenshot({ path: path.join(this.dir, file), fullPage: true });
    this.data.screenshots.push(shot);
    this.lastShot = shot;

    const axe = await new AxeBuilder({ page: this.page }).withTags(AXE_TAGS).analyze();
    for (const v of axe.violations) {
      const nodes = v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ');
      const f = { kind: 'axe' as const, page: where, detail: `${v.id} (${v.impact}): ${v.help} – ${nodes}` };
      if (allowed(f)) continue;
      const serious = v.impact === 'serious' || v.impact === 'critical';
      this.add(serious ? this.data.findings : this.data.hints, { ...f, step: name, screenshot: shot });
    }

    // A mobile browser zooms out to fit wide content, and innerWidth grows
    // with it; the width of the layout viewport (clientWidth) stays 360.
    const size = await this.page.evaluate(() => ({
      scroll: document.documentElement.scrollWidth,
      inner: Math.min(window.innerWidth, document.documentElement.clientWidth),
    }));
    if (size.scroll > size.inner) {
      const f = { kind: 'overflow' as const, page: where, detail: `scrollWidth ${size.scroll} px > Viewport ${size.inner} px` };
      if (!allowed(f)) this.add(this.data.findings, { ...f, step: name, screenshot: shot });
    }
    this.flush(name, shot);
  }

  /** After the test: what came after the last check, a failed step. */
  async finish(): Promise<void> {
    const failed = this.info.status !== this.info.expectedStatus;
    let shot = this.lastShot;
    if (failed && !this.page.isClosed()) {
      this.n++;
      const file = `${String(this.n).padStart(2, '0')}-fehler.png`;
      shot = path.posix.join(this.rel, file);
      await this.page.screenshot({ path: path.join(this.dir, file), fullPage: true }).catch(() => (shot = undefined));
      if (shot) this.data.screenshots.push(shot);
    }
    this.flush(this.lastStep, shot);
    if (failed) {
      const msg = this.info.error?.message ?? 'Schritt fehlgeschlagen';
      this.data.findings.push({
        kind: 'step',
        page: this.page.isClosed() ? '' : pathOf(this.page.url()),
        step: `nach „${this.lastStep}“`,
        detail: plain(msg),
        screenshot: shot,
      });
    }
    await this.info.attach(FINDINGS, { body: JSON.stringify(this.data), contentType: 'application/json' });
    const findings = this.data.findings.filter((f) => f.kind !== 'step');
    if (!this.data.selftest && !failed && findings.length > 0) {
      throw new Error(`${findings.length} Befund(e), siehe report.md`);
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
