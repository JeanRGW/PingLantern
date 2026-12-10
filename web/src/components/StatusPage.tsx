import { useEffect, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Clock,
  Globe,
  Lock,
  Radio,
  RefreshCw,
  Server,
  ShieldCheck,
  XCircle,
} from 'lucide-react';
import {
  api,
  daysUntil,
  formatDuration,
  type MonitorType,
  type PublicMonitor,
  type PublicStatusResponse,
} from '../api';
import { BrandIcon, BrandLogo } from './BrandLogo';

interface Props {
  onOpenAdmin: () => void;
}

function TypeBadge({ type }: { type: MonitorType }) {
  const cfg = {
    http: { label: 'HTTP(S)', icon: Globe, cls: 'bg-sky-500/10 text-sky-300 border-sky-500/20' },
    tcp: { label: 'TCP', icon: Server, cls: 'bg-violet-500/10 text-violet-300 border-violet-500/20' },
    ping: { label: 'PING', icon: Radio, cls: 'bg-amber-500/10 text-amber-300 border-amber-500/20' },
  }[type || 'http'];
  const Icon = cfg.icon;
  return (
    <span className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide ${cfg.cls}`}>
      <Icon className="h-2.5 w-2.5" />
      {cfg.label}
    </span>
  );
}

export function StatusPage({ onOpenAdmin }: Props) {
  const [data, setData] = useState<PublicStatusResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const load = async () => {
    try {
      const res = await api.publicStatus();
      setData(res);
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load status');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), 30_000);
    return () => clearInterval(id);
  }, []);

  const monitors = data?.monitors ?? [];
  const grouped = monitors.reduce<Record<string, PublicMonitor[]>>((acc, m) => {
    const key = m.group_name || 'General';
    (acc[key] ??= []).push(m);
    return acc;
  }, {});

  const upCount = monitors.filter((m) => m.current_status === 'up').length;
  const avgLatency = monitors.length
    ? Math.round(monitors.reduce((sum, m) => sum + m.last_latency_ms, 0) / monitors.length)
    : 0;
  const openIncidents = (data?.incidents ?? []).filter((i) => i.status === 'open').length;

  const bannerConfig = {
    operational: {
      bg: 'bg-gradient-to-r from-emerald-500/15 via-emerald-500/10 to-slate-900/60 border-emerald-500/30 text-emerald-300',
      icon: CheckCircle2,
      text: 'All Systems Operational',
      sub: 'Every public service and IP endpoint is responding normally.',
    },
    degraded: {
      bg: 'bg-gradient-to-r from-amber-500/15 via-amber-500/10 to-slate-900/60 border-amber-500/30 text-amber-300',
      icon: AlertTriangle,
      text: 'Partial System Degradation',
      sub: 'One or more monitored services are currently experiencing issues.',
    },
    major_outage: {
      bg: 'bg-gradient-to-r from-rose-500/15 via-rose-500/10 to-slate-900/60 border-rose-500/30 text-rose-300',
      icon: XCircle,
      text: 'Major Outage Detected',
      sub: 'All monitored services are currently unreachable.',
    },
  }[data?.overall_status ?? 'operational'];

  const BannerIcon = bannerConfig.icon;

  return (
    <div className="min-h-screen text-slate-100">
      <header className="sticky top-0 z-20 border-b border-slate-800/80 bg-[#070b14]/85 backdrop-blur-md">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-4 py-3.5 sm:px-6">
          <BrandLogo
            size={38}
            subtitle={data?.title && data.title !== 'PingLantern Status' ? data.title : 'Live Uptime, IP & SSL Status'}
          />

          <div className="flex items-center gap-2">
            <button
              onClick={() => void load()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-900/80 px-3 py-1.5 text-xs font-medium text-slate-300 transition hover:border-slate-700 hover:text-white"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              Refresh
            </button>
            <button
              onClick={onOpenAdmin}
              className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-300 transition hover:bg-amber-500/20"
            >
              <Lock className="h-3.5 w-3.5" />
              Admin Panel
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-5xl space-y-8 px-4 py-8 sm:px-6">
        {error && (
          <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-4 text-sm text-rose-300">
            {error}
          </div>
        )}

        {/* Overall status hero banner */}
        <section className={`flex flex-wrap items-center justify-between gap-4 rounded-2xl border p-6 shadow-lg ${bannerConfig.bg}`}>
          <div className="flex items-start gap-3.5">
            <BannerIcon className="mt-0.5 h-7 w-7 shrink-0" />
            <div>
              <p className="text-lg font-semibold tracking-tight">{bannerConfig.text}</p>
              <p className="mt-0.5 text-xs opacity-85">{bannerConfig.sub}</p>
            </div>
          </div>
          <div className="text-right text-xs opacity-80">
            <div className="inline-flex items-center gap-1.5 font-medium">
              <Activity className="h-3.5 w-3.5" />
              Auto-refreshes every 30s
            </div>
            {data?.generated_at && (
              <div className="mt-0.5 text-[11px] opacity-75">
                Last updated {new Date(data.generated_at).toLocaleTimeString()}
              </div>
            )}
          </div>
        </section>

        {/* Quick stats row */}
        {monitors.length > 0 && (
          <section className="grid grid-cols-3 gap-3">
            <div className="rounded-xl border border-slate-800/80 bg-slate-900/50 p-4">
              <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Operational</p>
              <p className="mt-1 text-2xl font-bold text-white">
                {upCount} <span className="text-sm font-normal text-slate-500">/ {monitors.length}</span>
              </p>
            </div>
            <div className="rounded-xl border border-slate-800/80 bg-slate-900/50 p-4">
              <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Avg Latency</p>
              <p className="mt-1 text-2xl font-bold text-amber-300">
                {avgLatency} <span className="text-sm font-normal text-slate-500">ms</span>
              </p>
            </div>
            <div className="rounded-xl border border-slate-800/80 bg-slate-900/50 p-4">
              <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Active Incidents</p>
              <p className={`mt-1 text-2xl font-bold ${openIncidents > 0 ? 'text-rose-400' : 'text-emerald-400'}`}>
                {openIncidents}
              </p>
            </div>
          </section>
        )}

        {/* Monitor groups */}
        {loading ? (
          <div className="rounded-2xl border border-slate-800 bg-slate-900/50 p-10 text-center text-sm text-slate-400">
            Loading monitors...
          </div>
        ) : Object.keys(grouped).length === 0 ? (
          <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-12 text-center">
            <div className="mx-auto mb-4 flex justify-center">
              <BrandIcon size={54} />
            </div>
            <p className="text-base font-semibold text-white">No public monitors configured yet</p>
            <p className="mx-auto mt-1.5 max-w-md text-xs text-slate-400">
              Sign in to the Admin Panel to start monitoring websites, APIs, TCP ports, or IP addresses and publish their live uptime here.
            </p>
            <button
              onClick={onOpenAdmin}
              className="mt-5 inline-flex items-center gap-2 rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 transition hover:bg-amber-400"
            >
              <Lock className="h-3.5 w-3.5" />
              Open Admin Panel
            </button>
          </div>
        ) : (
          <div className="space-y-6">
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-500">
              <span>Each bar represents a 48-minute window over the last 24 hours (hover for details).</span>
              <div className="flex items-center gap-3">
                <span className="inline-flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-xs bg-emerald-500" /> Up</span>
                <span className="inline-flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-xs bg-amber-500" /> Degraded</span>
                <span className="inline-flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-xs bg-rose-500" /> Down</span>
                <span className="inline-flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-xs bg-slate-800" /> No data</span>
              </div>
            </div>

            {Object.entries(grouped).map(([group, groupMonitors]) => (
              <section key={group} className="space-y-2.5">
                <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                  {group}
                </h2>
                <div className="divide-y divide-slate-800/80 overflow-hidden rounded-2xl border border-slate-800/90 bg-slate-900/60 shadow-sm">
                  {groupMonitors.map((m) => {
                    const sslDays = daysUntil(m.ssl_expires_at);
                    return (
                      <div key={m.id} className="space-y-3 p-4 sm:p-5">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex flex-wrap items-center gap-2">
                            <span
                              className={`h-2.5 w-2.5 rounded-full ${
                                m.current_status === 'up'
                                  ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.7)]'
                                  : m.current_status === 'down'
                                    ? 'bg-rose-500 shadow-[0_0_8px_rgba(244,63,94,0.7)]'
                                    : 'bg-slate-500'
                              }`}
                            />
                            <span className="font-semibold text-white">{m.name}</span>
                            <TypeBadge type={m.type} />
                            {sslDays !== null && (
                              <span
                                className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                                  sslDays <= 7
                                    ? 'bg-rose-500/15 text-rose-300'
                                    : sslDays <= 30
                                      ? 'bg-amber-500/15 text-amber-300'
                                      : 'bg-slate-800 text-slate-300'
                                }`}
                              >
                                <ShieldCheck className="h-3 w-3" />
                                SSL {sslDays}d
                              </span>
                            )}
                          </div>

                          <div className="flex items-center gap-4 text-xs text-slate-400">
                            <span className="font-mono text-slate-300">{m.last_latency_ms} ms</span>
                            <span className="font-semibold text-emerald-400">
                              {m.uptime_24h.toFixed(2)}% <span className="font-normal text-slate-500">24h</span>
                            </span>
                            <span className="hidden sm:inline text-slate-400">
                              {m.uptime_30d.toFixed(2)}% <span className="text-slate-500">30d</span>
                            </span>
                          </div>
                        </div>

                        <div className="flex h-7 items-stretch gap-1" aria-label="24h uptime bars">
                          {m.bars.map((b, idx) => {
                            const color =
                              b.status === 'up'
                                ? 'bg-emerald-500/85 hover:bg-emerald-400'
                                : b.status === 'degraded'
                                  ? 'bg-amber-500/85 hover:bg-amber-400'
                                  : b.status === 'down'
                                    ? 'bg-rose-500/85 hover:bg-rose-400'
                                    : 'bg-slate-800/90 hover:bg-slate-700';
                            return (
                              <div
                                key={idx}
                                title={`${new Date(b.bucket_start).toLocaleString()} — ${
                                  b.total === 0
                                    ? 'No checks recorded'
                                    : `${b.up}/${b.total} up (${b.avg_latency_ms}ms avg)`
                                }`}
                                className={`flex-1 rounded-sm transition ${color}`}
                              />
                            );
                          })}
                        </div>
                      </div>
                    );
                  })}
                </div>
              </section>
            ))}
          </div>
        )}

        {/* Recent incidents */}
        <section className="space-y-3">
          <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">
            Recent Incidents
          </h2>
          {!data?.incidents.length ? (
            <div className="rounded-2xl border border-slate-800/80 bg-slate-900/40 p-6 text-sm text-slate-400">
              No incidents recorded. Everything has been smooth sailing.
            </div>
          ) : (
            <div className="space-y-2.5">
              {data.incidents.map((inc) => (
                <div
                  key={inc.id}
                  className="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-slate-800/90 bg-slate-900/60 p-4"
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span
                        className={`rounded-full px-2 py-0.5 text-[11px] font-semibold uppercase ${
                          inc.status === 'open'
                            ? 'bg-rose-500/20 text-rose-300'
                            : 'bg-emerald-500/15 text-emerald-300'
                        }`}
                      >
                        {inc.status}
                      </span>
                      <span className="font-medium text-white">{inc.monitor_name}</span>
                    </div>
                    <p className="mt-1 text-xs text-slate-400">{inc.cause || 'Connectivity failure'}</p>
                  </div>
                  <div className="text-right text-xs text-slate-400">
                    <div className="inline-flex items-center gap-1">
                      <Clock className="h-3.5 w-3.5" />
                      {new Date(inc.started_at).toLocaleString()}
                    </div>
                    {inc.status === 'resolved' && (
                      <div className="mt-0.5 text-slate-500">
                        Duration: {formatDuration(inc.duration_seconds)}
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </main>

      <footer className="mt-10 border-t border-slate-900 py-6 text-center text-xs text-slate-500">
        <div className="inline-flex items-center gap-2">
          <BrandIcon size={18} />
          <span>
            Powered by <strong className="text-amber-400">PingLantern</strong> · Self-hosted Uptime, IP &amp; SSL Monitor
          </span>
        </div>
      </footer>
    </div>
  );
}
