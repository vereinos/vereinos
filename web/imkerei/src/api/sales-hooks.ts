// Queries and writes of the sales pages (3e-ii). Everything is online only
// but the quick sale: its items are kept on the device (sales.products, 7
// days) and an anonymous sale without network waits in the offline queue
// as sale.create with its clientId. Customers never go on the device.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, ApiError, requestFile, saveFile } from '@/lib/api';
import { offlineSaleProducts, saveSaleProducts, takeSaleProducts } from '@/lib/offline';
import { enqueue, type QueueLabel, queueState, SALE_GROUP } from '@/lib/queue';
import { Commands, type SaveCommand, submit } from '@/lib/save';
import { boundAccount } from '@/lib/sync';
import type { CreatedSale, CustomerInput, DatevSettingsInput, SaleInput, SaleProduct, SaleProductInput } from '@/types';
import { keys } from './hooks';

export const salesKeys = {
  products: [...keys.sales, 'products'] as const,
  settings: [...keys.sales, 'settings'] as const,
  datev: [...keys.sales, 'datev'] as const,
  list: (query: string) => [...keys.sales, 'list', query] as const,
  sale: (id: string) => [...keys.sales, 'sale', id] as const,
  summary: (year: number) => [...keys.sales, 'summary', year] as const,
  trace: (lot: string) => [...keys.sales, 'trace', lot] as const,
  customers: [...keys.sales, 'customers'] as const,
  customer: (id: string) => [...keys.sales, 'customers', id] as const,
};

/** The items of the quick sale; offlineAt when they come from the device. */
export interface SaleProducts {
  products: SaleProduct[];
  offlineAt?: string;
}

export function useSaleProducts() {
  const qc = useQueryClient();
  return useQuery({
    queryKey: salesKeys.products,
    queryFn: async (): Promise<SaleProducts> => {
      const account = boundAccount() ?? undefined;
      try {
        const products = await api.saleProducts(account);
        if (account !== undefined && boundAccount() === account) void saveSaleProducts(products).catch(() => undefined);
        return { products };
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 0)) throw e;
        const stored = await offlineSaleProducts().catch(() => null);
        if (stored) return { products: stored.products, offlineAt: stored.at };
        const before = qc.getQueryData<SaleProducts>(salesKeys.products);
        if (before) return before;
        throw e;
      }
    },
  });
}

/** What a sale of the quick sale gave: the sale of the module, or queued without a number yet. */
export type SaleOutcome = { queued: false; sale: CreatedSale } | { queued: true };

/** All of sales and the stock change with a sale or a reversal. */
function invalidateSales(qc: ReturnType<typeof useQueryClient>) {
  return Promise.all([qc.invalidateQueries({ queryKey: keys.sales }), qc.invalidateQueries({ queryKey: keys.inventory })]);
}

/**
 * Books a sale of the quick sale. Without network or without an answer an
 * anonymous one waits in the offline queue (group sale) and the stock on
 * the device goes down by it; one with a customer needs the network. Trying
 * again with the same input sends the same command, with the same
 * clientId.
 */
export function useCreateSale() {
  const qc = useQueryClient();
  const [commands] = useState(() => new Commands());
  const mutation = useMutation({
    mutationFn: async ({ cmd, label, counts }: { cmd: SaveCommand; label: QueueLabel; counts: Record<string, number> }): Promise<SaleOutcome> => {
      const queueable = queueState().available === true && cmd.body.customerId === undefined;
      const toQueue = async (): Promise<SaleOutcome> => {
        await enqueue({ ...cmd, kind: 'sale.create' }, label, '', { group: SALE_GROUP });
        await takeSaleProducts(counts).catch(() => undefined);
        return { queued: true };
      };
      if (queueable && !navigator.onLine) return toQueue();
      try {
        return { queued: false, sale: await submit<CreatedSale>(cmd) };
      } catch (e) {
        if (queueable && e instanceof ApiError && e.status === 0) return toQueue();
        throw e;
      }
    },
    onSuccess: () => invalidateSales(qc),
    onSettled: (_data, error) => commands.settle('sale', error ?? undefined),
  });
  return {
    ...mutation,
    sell: (input: Omit<SaleInput, 'clientId'>, label: QueueLabel, counts: Record<string, number>, build: () => SaveCommand) =>
      mutation.mutateAsync({ cmd: commands.for('sale', { input: { ...input, date: undefined }, counts }, build), label, counts }),
  };
}

export function useSales(query: string) {
  return useQuery({ queryKey: salesKeys.list(query), queryFn: () => api.sales(query) });
}

export function useSale(id: string | undefined) {
  return useQuery({ queryKey: salesKeys.sale(id ?? ''), queryFn: () => api.sale(id!), enabled: !!id });
}

export function useReverseSale(id: string) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: () => api.reverseSale(id), onSuccess: () => invalidateSales(qc) });
}

export function useSalesSettings() {
  return useQuery({ queryKey: salesKeys.settings, queryFn: api.salesSettings });
}

export function usePutSalesSettings() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (commercial: boolean) => api.putSalesSettings(commercial),
    onSuccess: (v) => qc.setQueryData(salesKeys.settings, v),
  });
}

export function useDatevSettings() {
  return useQuery({ queryKey: salesKeys.datev, queryFn: api.datevSettings });
}

export function usePutDatevSettings() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: DatevSettingsInput) => api.putDatevSettings(input),
    onSuccess: (v) => qc.setQueryData(salesKeys.datev, v),
  });
}

export function useSetSalePrice() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ itemId, input }: { itemId: string; input: SaleProductInput }) => api.setSalePrice(itemId, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: salesKeys.products }),
  });
}

export function useSalesSummary(year: number) {
  return useQuery({ queryKey: salesKeys.summary(year), queryFn: () => api.salesSummary(year) });
}

export function useSaleTrace(lotNumber: string, enabled: boolean) {
  return useQuery({ queryKey: salesKeys.trace(lotNumber), queryFn: () => api.saleTrace(lotNumber), enabled });
}

export function useCustomers(enabled = true) {
  return useQuery({ queryKey: salesKeys.customers, queryFn: api.customers, enabled });
}

/** enabled false once the customer is being deleted: its page must not load it again into a 404. */
export function useCustomer(id: string | undefined, enabled = true) {
  return useQuery({ queryKey: salesKeys.customer(id ?? ''), queryFn: () => api.customer(id!), enabled: enabled && !!id });
}

export function useSaveCustomer() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id?: string; input: CustomerInput }) => (id ? api.updateCustomer(id, input) : api.createCustomer(input)),
    onSuccess: (c) => {
      qc.setQueryData(salesKeys.customer(c.id), c);
      return qc.invalidateQueries({ queryKey: salesKeys.customers, exact: true });
    },
  });
}

/** The customer's own query is left out: its page is still open until it navigates away. */
export function useDeleteCustomer(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteCustomer(id),
    onSuccess: () => {
      const own = salesKeys.customer(id);
      return qc.invalidateQueries({ queryKey: keys.sales, predicate: (q) => own.some((k, i) => q.queryKey[i] !== k) });
    },
  });
}

/** The address of the JSON export of a customer (Art. 15 GDPR), a download of the same origin. */
export const customerExportUrl = (id: string) => `/api/customers/${encodeURIComponent(id)}/export`;

/** The address of the CSV of a period (query of lib/sales.ts periodQuery). */
export const salesCsvUrl = (query: string) => `/api/sales/csv?${query}`;

/** The address of the DATEV booking batch of a period in one calendar year (query of lib/sales.ts periodQuery). */
export const salesDatevUrl = (query: string) => `/api/sales/datev?${query}`;

/**
 * Fetches the DATEV file of the period and hands it to the browser; the
 * answer is how many sales without payment it leaves out
 * (X-Imkerei-Skipped). A failure stays on the page as ApiError.
 */
export function useDatevExport() {
  return useMutation({
    mutationFn: async (query: string) => {
      const file = await requestFile(salesDatevUrl(query), 'EXTF_Buchungsstapel.csv');
      saveFile(file.blob, file.fileName);
      return { skipped: Number(file.headers.get('X-Imkerei-Skipped') ?? '0') || 0 };
    },
  });
}
