// AI applications connected over MCP (docs/mcp.md): the consent page
// /verbinden asks the person (/api/v1/mcp/requests), the security page
// lists and ends the connections of the own account
// (/api/v1/me/mcp/connections).
import { apiCall } from './api';
import { ApiError } from './auth';

const REQUESTS = '/api/v1/mcp/requests';
const CONNECTIONS = '/api/v1/me/mcp/connections';

export const CONNECT_PATH = '/verbinden';
/** Query parameter of CONNECT_PATH with the ID of the request. */
export const REQUEST_PARAM = 'anfrage';
export const RIGHT_MCP_USE = 'core.mcp.use';

/** The tools of the core; each has a text under mcp.tools.<name>. */
export const MCP_TOOLS = ['club_info', 'whoami', 'member_statistics', 'my_events', 'my_unread'] as const;

/** Texts of a module by language from its manifest. */
export type ModuleTexts = { de?: string; en?: string };

/** A reading tool of an active module the account may use now. */
export interface ModuleTool {
  /** Name outside, <module>__<name>. */
  name: string;
  module: string;
  moduleName: ModuleTexts;
  title: ModuleTexts;
  /** The result holds personal data. */
  personal: boolean;
}

/** The tools of one module, in the order the core lists them. */
export interface ModuleToolGroup {
  module: string;
  moduleName: ModuleTexts;
  tools: ModuleTool[];
}

export interface ConnectRequest {
  client: { id: string; name: string; host: string };
  redirectUri: string;
  /** Known tools the account may use now, in the order of MCP_TOOLS. */
  tools: string[];
  /** Those of tools whose result may hold personal data. */
  personalTools: string[];
  /** Tools of active modules, grouped by module. */
  moduleTools: ModuleToolGroup[];
  /** False without core.mcp.use: no buttons, an explanation instead. */
  allowed: boolean;
}

export interface Connection {
  id: string;
  clientName: string;
  clientHost: string;
  createdAt: Date;
  lastUsedAt?: Date;
}

const isString = (v: unknown): v is string => typeof v === 'string';

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function toDate(v: unknown): Date | undefined {
  if (!isString(v)) return undefined;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

function toTexts(v: unknown): ModuleTexts | undefined {
  if (!isRecord(v)) return undefined;
  const out: ModuleTexts = {};
  if (isString(v.de) && v.de) out.de = v.de;
  if (isString(v.en) && v.en) out.en = v.en;
  return out.de || out.en ? out : undefined;
}

function toModuleTool(v: unknown): ModuleTool | undefined {
  if (!isRecord(v) || !isString(v.name) || !isString(v.module) || typeof v.personal !== 'boolean') return undefined;
  const title = toTexts(v.title);
  if (!title) return undefined;
  return { name: v.name, module: v.module, moduleName: toTexts(v.module_name) ?? {}, title, personal: v.personal };
}

/** Groups tools by module, keeping the order of the modules and their tools. */
export function groupByModule(tools: ModuleTool[]): ModuleToolGroup[] {
  const groups: ModuleToolGroup[] = [];
  for (const tool of tools) {
    let g = groups.find((x) => x.module === tool.module);
    if (!g) {
      g = { module: tool.module, moduleName: tool.moduleName, tools: [] };
      groups.push(g);
    }
    g.tools.push(tool);
  }
  return groups;
}

/** The text in the language of the interface, else English, else German, else fallback. */
export function localText(texts: ModuleTexts, language: string, fallback: string): string {
  const lang = language.split('-')[0] === 'de' ? 'de' : 'en';
  return texts[lang] ?? texts.en ?? texts.de ?? fallback;
}

function toRequest(body: unknown): ConnectRequest {
  if (!isRecord(body) || !isRecord(body.client)) throw new ApiError(200, 'invalid_response');
  const { client } = body;
  if (
    !isString(client.id) ||
    !isString(client.name) ||
    !isString(client.host) ||
    !isString(body.redirect_uri) ||
    !Array.isArray(body.tools) ||
    !body.tools.every(isString) ||
    typeof body.allowed !== 'boolean'
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  const tools = body.tools as string[];
  // An older core sends no personal_tools.
  const personal = Array.isArray(body.personal_tools) ? body.personal_tools.filter(isString) : [];
  const moduleTools = Array.isArray(body.module_tools) ? body.module_tools.map(toModuleTool).filter((m): m is ModuleTool => m !== undefined) : [];
  return {
    client: { id: client.id, name: client.name, host: client.host },
    redirectUri: body.redirect_uri,
    tools: MCP_TOOLS.filter((name) => tools.includes(name)),
    personalTools: MCP_TOOLS.filter((name) => tools.includes(name) && personal.includes(name)),
    moduleTools: groupByModule(moduleTools),
    allowed: body.allowed,
  };
}

function toRedirect(body: unknown): string {
  if (!isRecord(body) || !isString(body.redirect)) throw new ApiError(200, 'invalid_response');
  // Only to an address the client registered; the core built it, but a
  // javascript: URL must never reach location.assign.
  const url = new URL(body.redirect);
  if (url.protocol !== 'https:' && url.protocol !== 'http:') throw new ApiError(200, 'invalid_response');
  return body.redirect;
}

export async function getRequest(id: string): Promise<ConnectRequest> {
  return toRequest(await apiCall('GET', `${REQUESTS}/${encodeURIComponent(id)}`));
}

/** Agrees; returns the address to send the browser back to the application. */
export async function approveRequest(id: string): Promise<string> {
  return toRedirect(await apiCall('POST', `${REQUESTS}/${encodeURIComponent(id)}/approve`));
}

/** Refuses; returns the address that tells the application. */
export async function denyRequest(id: string): Promise<string> {
  return toRedirect(await apiCall('POST', `${REQUESTS}/${encodeURIComponent(id)}/deny`));
}

function toConnection(v: unknown): Connection | undefined {
  if (!isRecord(v) || !isString(v.id) || !isString(v.client_name) || !isString(v.client_host)) return undefined;
  const createdAt = toDate(v.created_at);
  if (!createdAt) return undefined;
  return { id: v.id, clientName: v.client_name, clientHost: v.client_host, createdAt, lastUsedAt: toDate(v.last_used_at) };
}

export async function listConnections(): Promise<Connection[]> {
  const body = await apiCall('GET', CONNECTIONS);
  if (!isRecord(body) || !Array.isArray(body.connections)) throw new ApiError(200, 'invalid_response');
  return body.connections.map(toConnection).filter((c): c is Connection => c !== undefined);
}

export async function disconnect(id: string): Promise<void> {
  await apiCall('DELETE', `${CONNECTIONS}/${encodeURIComponent(id)}`);
}
