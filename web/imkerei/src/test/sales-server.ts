import { vi } from 'vitest';
import { accountHeader, type FakeServer, json } from './fake-server';
import type { Customer, DatevAccounts, DatevChart, DatevSettings, DatevSettingsInput, Sale, SaleLine, SaleProduct, SalesSummary, SaleTraceLine } from '@/types';

type Body = Record<string, unknown>;

/** A finished good of the quick sale. */
export function saleProduct(over: Partial<SaleProduct> = {}): SaleProduct {
  return {
    itemId: 'p-honey',
    name: 'Frühtracht · DIB 500 g',
    category: 'HONEY',
    unit: 'pcs',
    quantity: 10,
    salePriceCents: 650,
    vatRateBp: 700,
    vatRateDefault: false,
    lots: [],
    ...over,
  };
}

/** The default accounts of the module (internal/store/datev.go). */
export const DATEV_DEFAULTS: Record<DatevChart, DatevAccounts> = {
  SKR03: { cash: '1000', bank: '1200', revenue0: '8192', revenue7: '8300', revenue19: '8400' },
  SKR04: { cash: '1600', bank: '1800', revenue0: '4184', revenue7: '4300', revenue19: '4400' },
};

export function datevSettings(over: Partial<DatevSettings> = {}): DatevSettings {
  return {
    chart: 'SKR03',
    accounts: { ...DATEV_DEFAULTS.SKR03 },
    defaults: DATEV_DEFAULTS.SKR03,
    advisorNumber: null,
    clientNumber: null,
    confirmed: false,
    updatedAt: null,
    ...over,
  };
}

export function customer(over: Partial<Customer> = {}): Customer {
  return {
    id: 'c1',
    name: 'Hofladen Müller',
    street: 'Dorfstraße 1',
    postalCode: '09111',
    city: 'Chemnitz',
    country: null,
    email: 'laden@example.org',
    phone: null,
    notes: null,
    lastSaleAt: null,
    deleteAfter: '2029-10-26T10:00:00.000Z',
    createdAt: '2026-10-01T10:00:00.000Z',
    updatedAt: '2026-10-01T10:00:00.000Z',
    ...over,
  };
}

const vatIn = (gross: number, bp: number) => Math.sign(gross) * Math.round((Math.abs(gross) * bp) / (10000 + bp));

/**
 * The sales routes of the module on top of a FakeServer, as
 * internal/api/sales.go answers them (without its checks of the rules).
 * The other routes go to the FakeServer; its fail map and the account
 * check hold for these too.
 */
export class SalesFake {
  products: SaleProduct[] = [saleProduct(), saleProduct({ itemId: 'p-candle', name: 'Kerze', category: 'OTHER', quantity: 3, salePriceCents: 400, vatRateBp: 1900 })];
  sales: Sale[] = [];
  customers: Customer[] = [];
  commercial = false;
  datev: DatevSettings = datevSettings();
  /** X-Imkerei-Skipped of the DATEV file. */
  datevSkipped = 0;
  /** A failed DATEV file instead of the file: status and JSON body. */
  datevFailure: { status: number; body: unknown } | undefined;
  /** X-Imkerei-Truncated on the list. */
  truncated = false;
  summary: SalesSummary | undefined;
  trace: Record<string, SaleTraceLine[]> = {};
  /** How often a POST /api/sales is done but its answer gets lost. */
  losePost = 0;
  /** "METHOD path" of every sales call. */
  calls: string[] = [];
  private seq = 1;

  constructor(private server: FakeServer) {}

  install(): this {
    const inner = this.server.fetch;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(String(input), 'https://imkerei.example');
        if (!url.pathname.startsWith('/api/sales') && !url.pathname.startsWith('/api/customers')) return inner(input, init);
        const method = init?.method ?? 'GET';
        this.calls.push(`${method} ${url.pathname}${url.search}`);
        const account = accountHeader(init);
        if (account !== undefined && account !== this.server.me.account) return json({ statusCode: 412 }, 412);
        const failure = this.server.fail[`${method} ${url.pathname}`] ?? this.server.fail[`* ${url.pathname}`] ?? this.server.fail['*'];
        if (failure !== undefined) {
          if (failure === 0) throw new TypeError('Failed to fetch');
          return json({ statusCode: failure, message: 'server text that must not show' }, failure);
        }
        if (!this.server.me.rights.includes('imkerei.verkauf')) return json({ statusCode: 403 }, 403);
        const body = init?.body ? (JSON.parse(String(init.body)) as Body) : undefined;
        const answer = this.route(method, url, body);
        if (method === 'POST' && url.pathname === '/api/sales' && this.losePost > 0) {
          this.losePost--;
          throw new TypeError('Failed to fetch');
        }
        return answer;
      }),
    );
    return this;
  }

  private route(method: string, url: URL, body: Body | undefined): Response {
    const p = url.pathname.split('/').filter(Boolean).slice(1);
    const key = `${method} /${p.join('/')}`;
    if (key === 'GET /sales/products') return json(this.products);
    if (method === 'PUT' && p[0] === 'sales' && p[1] === 'products') {
      const prod = this.products.find((x) => x.itemId === p[2]);
      if (!prod) return json({ statusCode: 404 }, 404);
      prod.salePriceCents = (body!.salePriceCents as number | null) ?? null;
      if (body!.vatRateBp !== null && body!.vatRateBp !== undefined) {
        prod.vatRateBp = body!.vatRateBp as number;
        prod.vatRateDefault = false;
      }
      return json(prod);
    }
    if (key === 'GET /sales/settings') return json({ commercial: this.commercial });
    if (key === 'PUT /sales/settings') {
      this.commercial = body!.commercial as boolean;
      return json({ commercial: this.commercial });
    }
    if (key === 'GET /sales/datev/settings') return json(this.datev);
    if (key === 'GET /sales/datev') {
      if (this.datevFailure) return json(this.datevFailure.body, this.datevFailure.status);
      return new Response('"EXTF";700;21;"Buchungsstapel";13;\r\n', {
        status: 200,
        headers: {
          'Content-Type': 'text/csv; charset=windows-1252',
          'Content-Disposition': 'attachment; filename="EXTF_Buchungsstapel_2026-10-01_2026-10-26.csv"',
          'X-Imkerei-Skipped': String(this.datevSkipped),
        },
      });
    }
    if (key === 'PUT /sales/datev/settings') {
      const input = body as unknown as DatevSettingsInput;
      const chart = input.chart;
      const accounts = chart !== this.datev.chart ? DATEV_DEFAULTS[chart] : (input.accounts ?? this.datev.accounts);
      this.datev = {
        chart,
        accounts: { ...accounts },
        defaults: DATEV_DEFAULTS[chart],
        advisorNumber: input.advisorNumber,
        clientNumber: input.clientNumber,
        confirmed: chart !== this.datev.chart ? false : input.confirmed,
        updatedAt: new Date().toISOString(),
      };
      return json(this.datev);
    }
    if (key === 'GET /sales/summary') return this.summary ? json(this.summary) : json({ statusCode: 404 }, 404);
    if (key === 'GET /sales/trace') return json({ lot: url.searchParams.get('lot'), sales: this.trace[url.searchParams.get('lot') ?? ''] ?? [] });
    if (key === 'GET /sales') {
      const from = url.searchParams.get('from') ?? '';
      const to = url.searchParams.get('to') ?? '9999';
      const list = this.sales.filter((s) => s.date >= from && s.date <= to).sort((a, b) => b.date.localeCompare(a.date));
      return new Response(JSON.stringify(list), {
        status: 200,
        headers: { 'Content-Type': 'application/json', ...(this.truncated ? { 'X-Imkerei-Truncated': '1' } : {}) },
      });
    }
    if (key === 'POST /sales') return this.create(body!);
    if (method === 'GET' && p[0] === 'sales' && p.length === 2) {
      const s = this.sales.find((x) => x.id === p[1]);
      return s ? json(s) : json({ statusCode: 404 }, 404);
    }
    if (method === 'POST' && p[0] === 'sales' && p[2] === 'reverse') return this.reverse(p[1]!);
    if (key === 'GET /customers') return json([...this.customers].sort((a, b) => a.name.localeCompare(b.name)));
    if (key === 'POST /customers') {
      const c = customer({ ...(body as Partial<Customer>), id: `c${this.customers.length + 10}` });
      this.customers.push(c);
      return json(c, 201);
    }
    if (p[0] === 'customers' && p.length >= 2) {
      const c = this.customers.find((x) => x.id === p[1]);
      if (!c) return json({ statusCode: 404 }, 404);
      if (method === 'GET' && p[2] === 'export') {
        return json({ customer: c, sales: this.sales.filter((s) => s.customerId === c.id).map((s) => ({ saleId: s.id, receiptNumber: s.receiptNumber, buyer: s.buyer })) });
      }
      if (method === 'GET') return json(c);
      if (method === 'PATCH') {
        Object.assign(c, body, { updatedAt: new Date().toISOString() });
        return json(c);
      }
      if (method === 'DELETE') {
        this.customers = this.customers.filter((x) => x !== c);
        const kept = this.sales.filter((s) => s.customerId === c.id);
        for (const s of kept) s.customerId = null;
        return json({ salesWithBuyerCopy: kept.length, retainedUntil: kept.length > 0 ? '2029-12-31' : null });
      }
    }
    return json({ statusCode: 404 }, 404);
  }

  private create(body: Body): Response {
    const clientId = body.clientId as string | undefined;
    const before = clientId ? this.sales.find((s) => s.clientId === clientId) : undefined;
    if (before) return json({ ...before, stockWarnings: [] }, 200);
    const c = body.customerId ? this.customers.find((x) => x.id === body.customerId) : undefined;
    const warnings = [];
    const lines: SaleLine[] = [];
    for (const [i, l] of (body.lines as { itemId: string; quantity: number; unitPriceCents: number }[]).entries()) {
      const prod = this.products.find((x) => x.itemId === l.itemId)!;
      if (l.quantity > prod.quantity) {
        warnings.push({ itemId: prod.itemId, itemName: prod.name, unit: prod.unit, needed: l.quantity, available: Math.max(prod.quantity, 0) });
      }
      prod.quantity -= l.quantity;
      lines.push({
        id: `l${this.seq}-${i}`,
        position: i + 1,
        itemId: prod.itemId,
        description: prod.name,
        unit: prod.unit,
        quantity: l.quantity,
        unitPriceCents: l.unitPriceCents,
        vatRateBp: prod.vatRateBp,
        lotNumber: prod.category === 'HONEY' ? '2026-FT-01' : null,
        grossCents: Math.round(l.quantity * l.unitPriceCents),
      });
    }
    const s = this.sale({
      date: body.date as string,
      channel: body.channel as Sale['channel'],
      payment: body.payment as Sale['payment'],
      buyer: c ? { name: c.name, street: c.street, postalCode: c.postalCode, city: c.city, country: c.country } : null,
      customerId: c?.id ?? null,
      clientId: clientId ?? null,
      lines,
    });
    return json({ ...s, stockWarnings: warnings }, 201);
  }

  private reverse(id: string): Response {
    const orig = this.sales.find((s) => s.id === id);
    if (!orig) return json({ statusCode: 404 }, 404);
    if (orig.reversedBySaleId || orig.reversesSaleId) return json({ statusCode: 409 }, 409);
    for (const l of orig.lines) {
      const prod = this.products.find((x) => x.itemId === l.itemId);
      if (prod) prod.quantity += l.quantity;
    }
    const r = this.sale({
      date: new Date().toISOString(),
      channel: orig.channel,
      payment: orig.payment,
      buyer: orig.buyer,
      customerId: orig.customerId,
      clientId: null,
      lines: orig.lines.map((l) => ({ ...l, id: `${l.id}-r`, quantity: -l.quantity, grossCents: -l.grossCents })),
      reversesSaleId: orig.id,
      reversesReceiptNumber: orig.receiptNumber,
    });
    orig.reversedBySaleId = r.id;
    orig.reversedByReceiptNumber = r.receiptNumber;
    return json(r, 201);
  }

  /** Writes a sale with the next number, totals from its lines. */
  sale(over: Partial<Sale> & Pick<Sale, 'lines'>): Sale {
    const n = this.seq++;
    const byRate = new Map<number, number>();
    for (const l of over.lines) byRate.set(l.vatRateBp, (byRate.get(l.vatRateBp) ?? 0) + l.grossCents);
    const s: Sale = {
      id: `s${n}`,
      receiptNumber: `B2026-${String(n).padStart(5, '0')}`,
      date: '2026-10-26T10:00:00.000Z',
      channel: 'FARM_GATE',
      payment: 'CASH',
      anonymous: !over.buyer,
      buyer: null,
      customerId: null,
      note: null,
      clientId: null,
      reversesSaleId: null,
      reversesReceiptNumber: null,
      reversedBySaleId: null,
      reversedByReceiptNumber: null,
      retainUntil: '2029-12-31',
      totalGrossCents: over.lines.reduce((a, l) => a + l.grossCents, 0),
      vat: [...byRate].sort(([a], [b]) => a - b).map(([rateBp, grossCents]) => ({ rateBp, grossCents, vatCents: vatIn(grossCents, rateBp) })),
      createdAt: new Date().toISOString(),
      ...over,
    };
    s.anonymous = !s.buyer;
    this.sales.push(s);
    return s;
  }
}
