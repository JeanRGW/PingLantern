export interface HeartbeatBar {
  bucket_start: string;
  total: number;
  up: number;
  down: number;
  avg_latency_ms: number;
  status: 'up' | 'degraded' | 'down' | 'empty';
}

export type MonitorType = 'http' | 'tcp' | 'ping';

export interface PublicMonitor {
  id: string;
  name: string;
  type: MonitorType;
  group_name: string;
  current_status: 'up' | 'down' | 'unknown';
  last_latency_ms: number;
  last_checked_at?: string;
  ssl_expires_at?: string;
  uptime_24h: number;
  uptime_30d: number;
  bars: HeartbeatBar[];
}

export interface Incident {
  id: number;
  monitor_id: string;
  monitor_name: string;
  status: 'open' | 'resolved';
  cause: string;
  started_at: string;
  resolved_at?: string;
  duration_seconds: number;
}

export interface PublicStatusResponse {
  title: string;
  overall_status: 'operational' | 'degraded' | 'major_outage';
  generated_at: string;
  monitors: PublicMonitor[];
  incidents: Incident[];
}

export interface Monitor {
  id: string;
  name: string;
  type: MonitorType;
  url: string;
  method: string;
  interval_seconds: number;
  timeout_seconds: number;
  expected_status: number;
  keyword: string;
  retries: number;
  check_ssl: boolean;
  follow_redirects: boolean;
  public: boolean;
  enabled: boolean;
  group_name: string;
  headers: Record<string, string>;
  current_status: string;
  consecutive_failures: number;
  last_checked_at?: string;
  last_latency_ms: number;
  last_status_code: number;
  last_error?: string;
  ssl_expires_at?: string;
  ssl_issuer?: string;
}

export interface CheckResult {
  id: number;
  monitor_id: string;
  status: string;
  status_code: number;
  latency_ms: number;
  dns_ms: number;
  tls_ms: number;
  ttfb_ms: number;
  error_message?: string;
  ssl_days_left?: number;
  checked_at: string;
}

export interface NotificationChannel {
  id: string;
  name: string;
  type: 'discord' | 'telegram' | 'resend' | 'webhook';
  config: Record<string, string>;
  enabled: boolean;
  created_at: string;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  if (res.status === 204) {
    return undefined as T;
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data as T;
}

export const api = {
  publicStatus: () => request<PublicStatusResponse>('/api/public/status'),
  authMe: () => request<{ authenticated: boolean; auth_required: boolean }>('/api/auth/me'),
  login: (password: string) =>
    request<{ authenticated: boolean }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ password }),
    }),
  logout: () => request<{ authenticated: boolean }>('/api/auth/logout', { method: 'POST' }),

  listMonitors: () => request<{ monitors: Monitor[] }>('/api/admin/monitors'),
  createMonitor: (payload: Partial<Monitor>) =>
    request<Monitor>('/api/admin/monitors', { method: 'POST', body: JSON.stringify(payload) }),
  updateMonitor: (id: string, payload: Partial<Monitor>) =>
    request<Monitor>(`/api/admin/monitors/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteMonitor: (id: string) =>
    request<void>(`/api/admin/monitors/${id}`, { method: 'DELETE' }),
  checkMonitorNow: (id: string) =>
    request<unknown>(`/api/admin/monitors/${id}/check`, { method: 'POST' }),
  listMonitorChecks: (id: string, limit = 40) =>
    request<{ checks: CheckResult[] }>(`/api/admin/monitors/${id}/checks?limit=${limit}`),

  listIncidents: () => request<{ incidents: Incident[] }>('/api/admin/incidents'),

  listChannels: () => request<{ channels: NotificationChannel[] }>('/api/admin/channels'),
  createChannel: (payload: Partial<NotificationChannel>) =>
    request<NotificationChannel>('/api/admin/channels', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateChannel: (id: string, payload: Partial<NotificationChannel>) =>
    request<NotificationChannel>(`/api/admin/channels/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteChannel: (id: string) =>
    request<void>(`/api/admin/channels/${id}`, { method: 'DELETE' }),
  testChannel: (id: string) =>
    request<{ sent: boolean }>(`/api/admin/channels/${id}/test`, { method: 'POST' }),

  runBackup: () => request<{ key: string }>('/api/admin/backup/run', { method: 'POST' }),
};

export function daysUntil(iso?: string): number | null {
  if (!iso) return null;
  const diff = new Date(iso).getTime() - Date.now();
  return Math.floor(diff / (1000 * 60 * 60 * 24));
}

export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${seconds}s`;
  const mins = Math.floor(seconds / 60);
  if (mins < 60) return `${mins}m ${seconds % 60}s`;
  const hrs = Math.floor(mins / 60);
  return `${hrs}h ${mins % 60}m`;
}
