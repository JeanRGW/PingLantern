import { useEffect, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Clock,
  Flame,
  Lock,
  RefreshCw,
  ShieldCheck,
  XCircle,
} from 'lucide-react';
import { api, daysUntil, formatDuration, type PublicMonitor, type PublicStatusResponse } from '../api';

interface Props {
  onOpenAdmin: () => void;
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

  const grouped = (data?.monitors ?? []).reduce<Record<string, PublicMonitor[]>>((acc, m) => {
    const key = m.group_name || 'General';
    (acc[key] ??= []).push(m);
    return acc;
  }, {});

  const bannerConfig = {
    operational: {
      bg: 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300',
      icon: CheckCircle2,
      text: 'All Systems Operational',
    },
    degraded: {
      bg: 'bg-amber-500/10 border-amber-500/30 text-amber-300',
      icon: AlertTriangle,
      text: 'Partial System Degradation',
    },
    major_outage: {
      bg: 'bg-rose-500/10 border-rose-500/30 text-rose-300',
      icon: XCircle,
      text: 'Major Outage Detected',
    },
  }[data?.overall_status ?? 'operational'];

  const BannerIcon = bannerConfig.icon;

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800/80 bg-slate-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-4 py-4 sm:px-6">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400 ring-1 ring-amber-500/30">
              <Flame className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-lg font-semibold tracking-tight text-white">
                {data?.title || 'PingLantern Status'}
              </h1>
              <p className="text-xs text-slate-400">Live uptime &amp; SSL certificate monitoring</p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              onClick={() => void load()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-300 transition hover:border-slate-700 hover:text-white"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              Refresh
            </button>
            <button
              onClick={onOpenAdmin}
              className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-300 transition hover:bg-amber-500/20"
            >
              <Lock className="h-3.5 w-3.5" />
              Admin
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

        {/* Overall status banner */}
        <section className={`flex flex-wrap items-center justify-between gap-4 rounded-2xl border p-5 ${bannerConfig.bg}`}>
          <div className="flex items-center gap-3">
            <BannerIcon className="h-6 w-6 shrink-0" />
            <div>
              <p className="text-base font-semibold">{bannerConfig.text}</p>
              <p className="text-xs opacity-80">
                {data?.generated_at
                  ? `Updated ${new Date(data.generated_at).toLocaleTimeString()}`
                  : 'Loading latest checks...'}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-4 text-xs opacity-90">
            <span className="inline-flex items-center gap-1.5">
              <Activity className="h-4 w-4" />
              {data?.monitors.length ?? 0} monitored services
            </span>
          </div>
        </section>

        {/* Monitor groups */}
        {loading ? (
          <div className="rounded-2xl border border-slate-800 bg-slate-900/50 p-10 text-center text-sm text-slate-400">
            Loading monitors...
          </div>
        ) : Object.keys(grouped).length === 0 ? (
          <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-12 text-center">
            <Flame className="mx-auto mb-3 h-8 w-8 text-amber-400/70" />
            <p className="text-sm font-medium text-slate-200">No public monitors configured yet</p>
            <p className="mt-1 text-xs text-slate-400">
              Open the Admin panel to add your first HTTP(S) or SSL target.
            </p>
          </div>
        ) : (
          Object.entries(grouped).map(([group, monitors]) => (
            <section key={group} className="space-y-3">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                {group}
              </h2>
              <div className="divide-y divide-slate-800/80 overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/60">
                {monitors.map((m) => {
                  const sslDays = daysUntil(m.ssl_expires_at);
                  return (
                    <div key={m.id} className="space-y-3 p-4 sm:p-5">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2.5">
                          <span
                            className={`h-2.5 w-2.5 rounded-full ${
                              m.current_status === 'up'
                                ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.7)]'
                                : m.current_status === 'down'
                                  ? 'bg-rose-500 shadow-[0_0_8px_rgba(244,63,94,0.7)]'
                                  : 'bg-slate-500'
                            }`}
                          />
                          <span className="font-medium text-white">{m.name}</span>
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
                          <span>{m.last_latency_ms} ms</span>
                          <span className="font-medium text-emerald-400">
                            {m.uptime_24h.toFixed(2)}% (24h)
                          </span>
                          <span className="hidden sm:inline text-slate-500">
                            {m.uptime_30d.toFixed(2)}% (30d)
                          </span>
                        </div>
                      </div>

                      {/* 30-bucket heartbeat strip */}
                      <div className="flex h-7 items-stretch gap-1" aria-label="24h uptime bars">
                        {m.bars.map((b, idx) => {
                          const color =
                            b.status === 'up'
                              ? 'bg-emerald-500/85 hover:bg-emerald-400'
                              : b.status === 'degraded'
                                ? 'bg-amber-500/85 hover:bg-amber-400'
                                : b.status === 'down'
                                  ? 'bg-rose-500/85 hover:bg-rose-400'
                                  : 'bg-slate-800 hover:bg-slate-700';
                          return (
                            <div
                              key={idx}
                              title={`${new Date(b.bucket_start).toLocaleString()} — ${
                                b.total === 0
                                  ? 'No data'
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
          ))
        )}

        {/* Recent incidents */}
        <section className="space-y-3">
          <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">
            Recent Incidents
          </h2>
          {!data?.incidents.length ? (
            <div className="rounded-2xl border border-slate-800 bg-slate-900/40 p-6 text-sm text-slate-400">
              No incidents reported.
            </div>
          ) : (
            <div className="space-y-2.5">
              {data.incidents.map((inc) => (
                <div
                  key={inc.id}
                  className="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/60 p-4"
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

      <footer className="border-t border-slate-900 py-6 text-center text-xs text-slate-500">
        Powered by <span className="text-amber-400">PingLantern</span> · Self-hosted Uptime &amp; SSL Monitor
      </footer>
    </div>
  );
}
