import { useEffect, useState, type FormEvent } from 'react';
import {
  Activity,
  ArrowLeft,
  Bell,
  DatabaseBackup,
  Flame,
  LogOut,
  Play,
  Plus,
  Send,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import {
  api,
  daysUntil,
  formatDuration,
  type CheckResult,
  type Incident,
  type Monitor,
  type NotificationChannel,
} from '../api';

interface Props {
  onBackPublic: () => void;
}

type Tab = 'monitors' | 'channels' | 'incidents' | 'ops';

export function AdminDashboard({ onBackPublic }: Props) {
  const [authChecked, setAuthChecked] = useState(false);
  const [authenticated, setAuthenticated] = useState(false);
  const [password, setPassword] = useState('');
  const [loginError, setLoginError] = useState<string | null>(null);

  const [tab, setTab] = useState<Tab>('monitors');
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [selectedChecks, setSelectedChecks] = useState<{ monitor: Monitor; checks: CheckResult[] } | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  // New monitor form
  const [mName, setMName] = useState('');
  const [mURL, setMURL] = useState('https://');
  const [mGroup, setMGroup] = useState('Production');
  const [mInterval, setMInterval] = useState(60);
  const [mExpected, setMExpected] = useState(200);
  const [mKeyword, setMKeyword] = useState('');
  const [mRetries, setMRetries] = useState(2);

  // New channel form
  const [cName, setCName] = useState('');
  const [cType, setCType] = useState<'discord' | 'telegram' | 'resend' | 'webhook'>('discord');
  const [cConfig, setCConfig] = useState<Record<string, string>>({});

  const notify = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(null), 4000);
  };

  const refreshAll = async () => {
    const [mRes, cRes, iRes] = await Promise.all([
      api.listMonitors(),
      api.listChannels(),
      api.listIncidents(),
    ]);
    setMonitors(mRes.monitors);
    setChannels(cRes.channels);
    setIncidents(iRes.incidents);
  };

  useEffect(() => {
    void api.authMe().then((res) => {
      setAuthenticated(res.authenticated);
      setAuthChecked(true);
      if (res.authenticated) {
        void refreshAll();
      }
    });
  }, []);

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api.login(password);
      setAuthenticated(true);
      setLoginError(null);
      setPassword('');
      await refreshAll();
    } catch (err) {
      setLoginError(err instanceof Error ? err.message : 'Login failed');
    }
  };

  const handleCreateMonitor = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api.createMonitor({
        name: mName,
        url: mURL,
        group_name: mGroup,
        interval_seconds: mInterval,
        expected_status: mExpected,
        keyword: mKeyword,
        retries: mRetries,
        check_ssl: true,
        follow_redirects: true,
        public: true,
        enabled: true,
      });
      setMName('');
      setMURL('https://');
      setMKeyword('');
      notify('Monitor created');
      await refreshAll();
    } catch (err) {
      notify(`Error: ${err instanceof Error ? err.message : 'failed'}`);
    }
  };

  const handleCreateChannel = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api.createChannel({
        name: cName,
        type: cType,
        config: cConfig,
        enabled: true,
      });
      setCName('');
      setCConfig({});
      notify('Notification channel added');
      await refreshAll();
    } catch (err) {
      notify(`Error: ${err instanceof Error ? err.message : 'failed'}`);
    }
  };

  const inspectChecks = async (m: Monitor) => {
    const res = await api.listMonitorChecks(m.id, 30);
    setSelectedChecks({ monitor: m, checks: res.checks });
  };

  if (!authChecked) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-950 text-sm text-slate-400">
        Checking session...
      </div>
    );
  }

  if (!authenticated) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-950 px-4">
        <form
          onSubmit={(e) => void handleLogin(e)}
          className="w-full max-w-sm space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-xl"
        >
          <div className="flex items-center gap-2.5">
            <Flame className="h-6 w-6 text-amber-400" />
            <h1 className="text-lg font-semibold text-white">PingLantern Admin</h1>
          </div>
          {loginError && (
            <p className="rounded-lg bg-rose-500/15 px-3 py-2 text-xs text-rose-300">{loginError}</p>
          )}
          <div>
            <label className="mb-1 block text-xs text-slate-400">Admin Password</label>
            <input
              type="password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-amber-400 focus:outline-none"
              placeholder="Enter admin password"
            />
          </div>
          <button
            type="submit"
            className="w-full rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 transition hover:bg-amber-400"
          >
            Sign In
          </button>
          <button
            type="button"
            onClick={onBackPublic}
            className="w-full text-center text-xs text-slate-400 hover:text-slate-200"
          >
            Back to Public Status Page
          </button>
        </form>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800 bg-slate-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-4 sm:px-6">
          <div className="flex items-center gap-3">
            <Flame className="h-6 w-6 text-amber-400" />
            <span className="text-base font-semibold text-white">PingLantern Admin</span>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={onBackPublic}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-900"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Status Page
            </button>
            <button
              onClick={() => void api.logout().then(() => setAuthenticated(false))}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-900"
            >
              <LogOut className="h-3.5 w-3.5" />
              Logout
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl space-y-6 px-4 py-6 sm:px-6">
        {toast && (
          <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-2.5 text-xs font-medium text-amber-200">
            {toast}
          </div>
        )}

        {/* Navigation tabs */}
        <div className="flex flex-wrap gap-2 border-b border-slate-800 pb-3">
          {(
            [
              ['monitors', 'Monitors', Activity],
              ['channels', 'Alert Channels', Bell],
              ['incidents', 'Incidents', ShieldCheck],
              ['ops', 'Operations & Backup', DatabaseBackup],
            ] as const
          ).map(([id, label, Icon]) => (
            <button
              key={id}
              onClick={() => setTab(id)}
              className={`inline-flex items-center gap-2 rounded-lg px-3.5 py-2 text-xs font-medium transition ${
                tab === id
                  ? 'bg-amber-500 text-slate-950'
                  : 'bg-slate-900 text-slate-300 hover:bg-slate-800'
              }`}
            >
              <Icon className="h-4 w-4" />
              {label}
            </button>
          ))}
        </div>

        {/* MONITORS TAB */}
        {tab === 'monitors' && (
          <div className="grid gap-6 lg:grid-cols-3">
            <form
              onSubmit={(e) => void handleCreateMonitor(e)}
              className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-5 lg:col-span-1"
            >
              <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
                <Plus className="h-4 w-4 text-amber-400" />
                Add Monitor
              </h2>
              <input
                required
                placeholder="Name (e.g. EducaDOR Web)"
                value={mName}
                onChange={(e) => setMName(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
              />
              <input
                required
                type="url"
                placeholder="https://example.com/health"
                value={mURL}
                onChange={(e) => setMURL(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
              />
              <div className="grid grid-cols-2 gap-2">
                <input
                  placeholder="Group"
                  value={mGroup}
                  onChange={(e) => setMGroup(e.target.value)}
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                />
                <input
                  type="number"
                  min={10}
                  value={mInterval}
                  onChange={(e) => setMInterval(Number(e.target.value))}
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  title="Interval (seconds)"
                />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <input
                  type="number"
                  value={mExpected}
                  onChange={(e) => setMExpected(Number(e.target.value))}
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  title="Expected HTTP status"
                />
                <input
                  type="number"
                  min={0}
                  max={5}
                  value={mRetries}
                  onChange={(e) => setMRetries(Number(e.target.value))}
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  title="Retries before incident"
                />
              </div>
              <input
                placeholder="Optional body keyword (e.g. ok)"
                value={mKeyword}
                onChange={(e) => setMKeyword(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
              />
              <button
                type="submit"
                className="w-full rounded-lg bg-amber-500 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
              >
                Create Monitor
              </button>
            </form>

            <div className="space-y-3 lg:col-span-2">
              {monitors.map((m) => {
                const sslDays = daysUntil(m.ssl_expires_at);
                return (
                  <div
                    key={m.id}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span
                          className={`h-2.5 w-2.5 rounded-full ${
                            m.current_status === 'up'
                              ? 'bg-emerald-400'
                              : m.current_status === 'down'
                                ? 'bg-rose-500'
                                : 'bg-slate-500'
                          }`}
                        />
                        <button
                          onClick={() => void inspectChecks(m)}
                          className="truncate text-sm font-medium text-white hover:text-amber-300"
                        >
                          {m.name}
                        </button>
                        <span className="rounded bg-slate-800 px-2 py-0.5 text-[10px] text-slate-400">
                          {m.group_name}
                        </span>
                      </div>
                      <p className="mt-0.5 truncate text-xs text-slate-400">{m.url}</p>
                      <div className="mt-1.5 flex flex-wrap gap-3 text-[11px] text-slate-500">
                        <span>Every {m.interval_seconds}s</span>
                        <span>Last: {m.last_latency_ms}ms (HTTP {m.last_status_code || '-'})</span>
                        {sslDays !== null && <span>SSL: {sslDays}d left</span>}
                        {m.last_error && <span className="text-rose-400">{m.last_error}</span>}
                      </div>
                    </div>

                    <div className="flex items-center gap-1.5">
                      <button
                        title="Run probe now"
                        onClick={() =>
                          void api
                            .checkMonitorNow(m.id)
                            .then(() => {
                              notify(`Checked ${m.name}`);
                              return refreshAll();
                            })
                        }
                        className="rounded-lg border border-slate-700 p-2 text-slate-300 hover:bg-slate-800 hover:text-amber-300"
                      >
                        <Play className="h-3.5 w-3.5" />
                      </button>
                      <button
                        title="Delete monitor"
                        onClick={() =>
                          void api.deleteMonitor(m.id).then(() => {
                            notify(`Deleted ${m.name}`);
                            return refreshAll();
                          })
                        }
                        className="rounded-lg border border-slate-700 p-2 text-slate-300 hover:border-rose-500/40 hover:text-rose-400"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                );
              })}

              {selectedChecks && (
                <div className="rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="text-xs font-semibold text-amber-300">
                      Recent Checks — {selectedChecks.monitor.name}
                    </h3>
                    <button
                      onClick={() => setSelectedChecks(null)}
                      className="text-xs text-slate-400 hover:text-white"
                    >
                      Close
                    </button>
                  </div>
                  <div className="max-h-56 overflow-y-auto text-xs">
                    <table className="w-full text-left">
                      <thead className="text-slate-500">
                        <tr>
                          <th className="py-1">Time</th>
                          <th>Status</th>
                          <th>HTTP</th>
                          <th>Total</th>
                          <th>DNS / TLS / TTFB</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-800/70">
                        {selectedChecks.checks.map((c) => (
                          <tr key={c.id}>
                            <td className="py-1.5 text-slate-400">
                              {new Date(c.checked_at).toLocaleTimeString()}
                            </td>
                            <td className={c.status === 'up' ? 'text-emerald-400' : 'text-rose-400'}>
                              {c.status.toUpperCase()}
                            </td>
                            <td>{c.status_code || '-'}</td>
                            <td>{c.latency_ms}ms</td>
                            <td className="text-slate-500">
                              {c.dns_ms} / {c.tls_ms} / {c.ttfb_ms}ms
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}
            </div>
          </div>
        )}

        {/* CHANNELS TAB */}
        {tab === 'channels' && (
          <div className="grid gap-6 lg:grid-cols-3">
            <form
              onSubmit={(e) => void handleCreateChannel(e)}
              className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-5"
            >
              <h2 className="text-sm font-semibold text-white">Add Notification Channel</h2>
              <input
                required
                placeholder="Channel Name (e.g. Ops Discord)"
                value={cName}
                onChange={(e) => setCName(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
              />
              <select
                value={cType}
                onChange={(e) => {
                  setCType(e.target.value as typeof cType);
                  setCConfig({});
                }}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
              >
                <option value="discord">Discord Webhook</option>
                <option value="telegram">Telegram Bot</option>
                <option value="resend">Resend Email</option>
                <option value="webhook">Generic HMAC Webhook</option>
              </select>

              {cType === 'discord' && (
                <input
                  required
                  placeholder="Discord Webhook URL"
                  value={cConfig.webhook_url ?? ''}
                  onChange={(e) => setCConfig({ webhook_url: e.target.value })}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                />
              )}
              {cType === 'telegram' && (
                <>
                  <input
                    required
                    placeholder="Telegram Bot Token"
                    value={cConfig.bot_token ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, bot_token: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                  <input
                    required
                    placeholder="Chat ID"
                    value={cConfig.chat_id ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, chat_id: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                </>
              )}
              {cType === 'resend' && (
                <>
                  <input
                    required
                    placeholder="Resend API Key (re_...)"
                    value={cConfig.api_key ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, api_key: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                  <input
                    required
                    placeholder="From (alerts@yourdomain.com)"
                    value={cConfig.from ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, from: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                  <input
                    required
                    placeholder="To (ops@yourdomain.com)"
                    value={cConfig.to ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, to: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                </>
              )}
              {cType === 'webhook' && (
                <>
                  <input
                    required
                    placeholder="Target URL"
                    value={cConfig.url ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, url: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                  <input
                    placeholder="Optional HMAC Secret"
                    value={cConfig.secret ?? ''}
                    onChange={(e) => setCConfig({ ...cConfig, secret: e.target.value })}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
                  />
                </>
              )}
              <button
                type="submit"
                className="w-full rounded-lg bg-amber-500 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
              >
                Save Channel
              </button>
            </form>

            <div className="space-y-3 lg:col-span-2">
              {channels.map((ch) => (
                <div
                  key={ch.id}
                  className="flex items-center justify-between rounded-2xl border border-slate-800 bg-slate-900/60 p-4"
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-medium text-white">{ch.name}</span>
                      <span className="rounded bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold uppercase text-amber-300">
                        {ch.type}
                      </span>
                    </div>
                    <p className="mt-1 text-xs text-slate-500">
                      Created {new Date(ch.created_at).toLocaleString()}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() =>
                        void api
                          .testChannel(ch.id)
                          .then(() => notify(`Test alert sent to ${ch.name}`))
                          .catch((e: Error) => notify(`Test failed: ${e.message}`))
                      }
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
                    >
                      <Send className="h-3.5 w-3.5" />
                      Test
                    </button>
                    <button
                      onClick={() =>
                        void api.deleteChannel(ch.id).then(() => {
                          notify(`Deleted ${ch.name}`);
                          return refreshAll();
                        })
                      }
                      className="rounded-lg border border-slate-700 p-2 text-slate-400 hover:text-rose-400"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* INCIDENTS TAB */}
        {tab === 'incidents' && (
          <div className="space-y-2.5">
            {incidents.map((inc) => (
              <div
                key={inc.id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-900/60 p-4"
              >
                <div>
                  <span
                    className={`mr-2 rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase ${
                      inc.status === 'open'
                        ? 'bg-rose-500/20 text-rose-300'
                        : 'bg-emerald-500/15 text-emerald-300'
                    }`}
                  >
                    {inc.status}
                  </span>
                  <span className="font-medium text-white">{inc.monitor_name}</span>
                  <p className="mt-1 text-xs text-slate-400">{inc.cause}</p>
                </div>
                <div className="text-right text-xs text-slate-500">
                  <div>{new Date(inc.started_at).toLocaleString()}</div>
                  {inc.status === 'resolved' && (
                    <div>Duration: {formatDuration(inc.duration_seconds)}</div>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}

        {/* OPERATIONS TAB */}
        {tab === 'ops' && (
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
              <h2 className="text-sm font-semibold text-white">SQLite Snapshot Backup (S3 / R2)</h2>
              <p className="text-xs text-slate-400">
                Runs a consistent <code className="text-amber-300">VACUUM INTO</code> snapshot, gzips
                it, and uploads it to your configured S3/Cloudflare R2 bucket.
              </p>
              <button
                onClick={() =>
                  void api
                    .runBackup()
                    .then((res) => notify(`Snapshot uploaded: ${res.key}`))
                    .catch((e: Error) => notify(`Backup error: ${e.message}`))
                }
                className="inline-flex items-center gap-2 rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
              >
                <DatabaseBackup className="h-4 w-4" />
                Run Snapshot Now
              </button>
            </div>

            <div className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
              <h2 className="text-sm font-semibold text-white">Observability Endpoints</h2>
              <div className="flex flex-col gap-2 text-xs">
                <a href="/healthz" target="_blank" className="text-amber-300 hover:underline">
                  /healthz — Liveness probe
                </a>
                <a href="/readyz" target="_blank" className="text-amber-300 hover:underline">
                  /readyz — Readiness probe (SQLite + Scheduler watchdog)
                </a>
                <a href="/metrics" target="_blank" className="text-amber-300 hover:underline">
                  /metrics — Prometheus metrics
                </a>
              </div>
            </div>
          </div>
        )}
      </main>
    </div>
  );
}
