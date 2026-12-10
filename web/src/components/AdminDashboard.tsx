import { useEffect, useState, type FormEvent } from 'react';
import {
  Activity,
  ArrowLeft,
  Bell,
  BookOpen,
  DatabaseBackup,
  Eye,
  EyeOff,
  Globe,
  HelpCircle,
  Info,
  LogOut,
  Pencil,
  Play,
  Plus,
  Radio,
  Send,
  Server,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react';
import {
  api,
  daysUntil,
  formatDuration,
  type CheckResult,
  type Incident,
  type Monitor,
  type MonitorType,
  type NotificationChannel,
} from '../api';
import { BrandIcon, BrandLogo } from './BrandLogo';

interface Props {
  onBackPublic: () => void;
}

type Tab = 'monitors' | 'channels' | 'incidents' | 'ops';

const MONITOR_TYPE_META: Record<
  MonitorType,
  {
    label: string;
    short: string;
    icon: typeof Globe;
    targetLabel: string;
    placeholder: string;
    hint: string;
  }
> = {
  http: {
    label: 'HTTP(S) URL',
    short: 'HTTP(S)',
    icon: Globe,
    targetLabel: 'Endpoint URL',
    placeholder: 'https://example.com/health or http://203.0.113.10:8080',
    hint: 'Checks HTTP status code, latency breakdown (DNS/TLS/TTFB), optional body keyword, and SSL expiry.',
  },
  tcp: {
    label: 'TCP Port (IP:Port)',
    short: 'TCP',
    icon: Server,
    targetLabel: 'IP Address or Host with Port',
    placeholder: '1.1.1.1:443 or 203.0.113.10:22',
    hint: 'Opens a TCP connection to any IPv4/IPv6 or hostname + port (SSH, Postgres, Redis, HTTPS). No SSL required.',
  },
  ping: {
    label: 'ICMP Ping (IP)',
    short: 'PING',
    icon: Radio,
    targetLabel: 'IP Address or Hostname',
    placeholder: '1.1.1.1 or 8.8.8.8',
    hint: 'Sends an ICMP echo ping directly to an IP or host to monitor network reachability without HTTP/SSL.',
  },
};

export function AdminDashboard({ onBackPublic }: Props) {
  const [authChecked, setAuthChecked] = useState(false);
  const [authenticated, setAuthenticated] = useState(false);
  const [password, setPassword] = useState('');
  const [loginError, setLoginError] = useState<string | null>(null);

  const [tab, setTab] = useState<Tab>('monitors');
  const [showGuide, setShowGuide] = useState(true);
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [selectedChecks, setSelectedChecks] = useState<{ monitor: Monitor; checks: CheckResult[] } | null>(null);
  const [toast, setToast] = useState<{ text: string; kind: 'ok' | 'err' } | null>(null);

  // Monitor form state (supports both create and edit)
  const [editingId, setEditingId] = useState<string | null>(null);
  const [mType, setMType] = useState<MonitorType>('http');
  const [mName, setMName] = useState('');
  const [mURL, setMURL] = useState('https://');
  const [mGroup, setMGroup] = useState('Production');
  const [mInterval, setMInterval] = useState(60);
  const [mTimeout, setMTimeout] = useState(10);
  const [mExpected, setMExpected] = useState(200);
  const [mKeyword, setMKeyword] = useState('');
  const [mRetries, setMRetries] = useState(2);
  const [mCheckSSL, setMCheckSSL] = useState(true);
  const [mPublic, setMPublic] = useState(true);
  const [mEnabled, setMEnabled] = useState(true);

  // Channel form state (supports both create and edit; saved secrets are never returned by the server)
  const [editingChannelId, setEditingChannelId] = useState<string | null>(null);
  const [cName, setCName] = useState('');
  const [cType, setCType] = useState<'discord' | 'telegram' | 'resend' | 'webhook'>('discord');
  const [cConfig, setCConfig] = useState<Record<string, string>>({});
  const [showChannelSecret, setShowChannelSecret] = useState(false);

  const notify = (text: string, kind: 'ok' | 'err' = 'ok') => {
    setToast({ text, kind });
    setTimeout(() => setToast(null), 4500);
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
    if (mRes.monitors.length > 0 && cRes.channels.length > 0) {
      setShowGuide(false);
    }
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

  const resetMonitorForm = () => {
    setEditingId(null);
    setMType('http');
    setMName('');
    setMURL('https://');
    setMGroup('Production');
    setMInterval(60);
    setMTimeout(10);
    setMExpected(200);
    setMKeyword('');
    setMRetries(2);
    setMCheckSSL(true);
    setMPublic(true);
    setMEnabled(true);
  };

  const startEditMonitor = (m: Monitor) => {
    setEditingId(m.id);
    setMType(m.type || 'http');
    setMName(m.name);
    setMURL(m.url);
    setMGroup(m.group_name || 'General');
    setMInterval(m.interval_seconds);
    setMTimeout(m.timeout_seconds);
    setMExpected(m.expected_status);
    setMKeyword(m.keyword || '');
    setMRetries(m.retries);
    setMCheckSSL(m.check_ssl);
    setMPublic(m.public);
    setMEnabled(m.enabled);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  const handleTypeChange = (nextType: MonitorType) => {
    setMType(nextType);
    if (!editingId) {
      if (nextType === 'http' && !mURL.startsWith('http')) setMURL('https://');
      if (nextType !== 'http' && mURL === 'https://') setMURL('');
    }
    if (nextType !== 'http') {
      setMCheckSSL(false);
    }
  };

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

  const handleSaveMonitor = async (e: FormEvent) => {
    e.preventDefault();
    const payload: Partial<Monitor> = {
      name: mName,
      type: mType,
      url: mURL,
      group_name: mGroup,
      interval_seconds: mInterval,
      timeout_seconds: mTimeout,
      expected_status: mType === 'http' ? mExpected : 0,
      keyword: mType === 'http' ? mKeyword : '',
      retries: mRetries,
      check_ssl: mType === 'http' ? mCheckSSL : false,
      follow_redirects: true,
      public: mPublic,
      enabled: mEnabled,
    };
    try {
      if (editingId) {
        await api.updateMonitor(editingId, payload);
        notify(`Updated monitor "${mName}"`);
      } else {
        await api.createMonitor(payload);
        notify(`Monitor "${mName}" created`);
      }
      resetMonitorForm();
      await refreshAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Failed to save monitor', 'err');
    }
  };

  const resetChannelForm = () => {
    setEditingChannelId(null);
    setCName('');
    setCType('discord');
    setCConfig({});
    setShowChannelSecret(false);
  };

  const startEditChannel = (ch: NotificationChannel) => {
    setEditingChannelId(ch.id);
    setCName(ch.name);
    setCType(ch.type);
    // Server never returns saved secrets; populate only non-secret fields.
    setCConfig({ ...(ch.config ?? {}) });
    setShowChannelSecret(false);
  };

  const handleSaveChannel = async (e: FormEvent) => {
    e.preventDefault();
    try {
      const payload = {
        name: cName,
        type: cType,
        config: cConfig,
        enabled: true,
      };
      if (editingChannelId) {
        await api.updateChannel(editingChannelId, payload);
        notify(`Notification channel "${cName}" updated`);
      } else {
        await api.createChannel(payload);
        notify('Notification channel added');
      }
      resetChannelForm();
      await refreshAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Failed to save channel', 'err');
    }
  };

  const inspectChecks = async (m: Monitor) => {
    const res = await api.listMonitorChecks(m.id, 30);
    setSelectedChecks({ monitor: m, checks: res.checks });
  };

  if (!authChecked) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-slate-400">
        Checking session...
      </div>
    );
  }

  if (!authenticated) {
    return (
      <div className="flex min-h-screen items-center justify-center px-4">
        <form
          onSubmit={(e) => void handleLogin(e)}
          className="w-full max-w-sm space-y-5 rounded-2xl border border-slate-800/90 bg-slate-900/90 p-7 shadow-2xl backdrop-blur"
        >
          <div className="flex flex-col items-center text-center">
            <BrandIcon size={56} />
            <h1 className="mt-3 text-xl font-bold tracking-tight text-white">
              Ping<span className="text-amber-400">Lantern</span>
            </h1>
            <p className="mt-1 text-xs text-slate-400">Sign in to manage monitors, IPs &amp; alerts</p>
          </div>
          {loginError && (
            <p className="rounded-lg border border-rose-500/30 bg-rose-500/15 px-3 py-2 text-xs text-rose-300">
              {loginError}
            </p>
          )}
          <div>
            <label htmlFor="admin-password" className="mb-1.5 block text-xs font-medium text-slate-300">
              Admin Password
            </label>
            <input
              id="admin-password"
              type="password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-sm text-white focus:border-amber-400 focus:outline-none"
              placeholder="Configured via PINGLANTERN_ADMIN_PASSWORD"
            />
          </div>
          <button
            type="submit"
            className="w-full rounded-lg bg-amber-500 px-4 py-2.5 text-sm font-semibold text-slate-950 shadow-lg shadow-amber-500/15 transition hover:bg-amber-400"
          >
            Sign In
          </button>
          <button
            type="button"
            onClick={onBackPublic}
            className="w-full text-center text-xs text-slate-400 transition hover:text-slate-200"
          >
            ← Back to Public Status Page
          </button>
        </form>
      </div>
    );
  }

  const upCount = monitors.filter((m) => m.current_status === 'up').length;
  const downCount = monitors.filter((m) => m.current_status === 'down').length;
  const activeMeta = MONITOR_TYPE_META[mType];

  return (
    <div className="min-h-screen text-slate-100">
      <header className="sticky top-0 z-20 border-b border-slate-800/80 bg-[#070b14]/85 backdrop-blur-md">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3.5 sm:px-6">
          <BrandLogo size={36} badge="Admin" subtitle="Uptime, IP & SSL Control Center" />
          <div className="flex items-center gap-2">
            <button
              onClick={() => setShowGuide((v) => !v)}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition ${
                showGuide
                  ? 'border-amber-500/40 bg-amber-500/10 text-amber-300'
                  : 'border-slate-800 bg-slate-900/80 text-slate-300 hover:text-white'
              }`}
            >
              <BookOpen className="h-3.5 w-3.5" />
              Guide
            </button>
            <button
              onClick={onBackPublic}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-900/80 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800 hover:text-white"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Status Page
            </button>
            <button
              onClick={() => void api.logout().then(() => setAuthenticated(false))}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-900/80 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800 hover:text-white"
            >
              <LogOut className="h-3.5 w-3.5" />
              Logout
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl space-y-6 px-4 py-6 sm:px-6">
        {toast && (
          <div
            className={`flex items-center justify-between rounded-xl border px-4 py-3 text-xs font-medium ${
              toast.kind === 'err'
                ? 'border-rose-500/30 bg-rose-500/10 text-rose-200'
                : 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
            }`}
          >
            <span>{toast.text}</span>
            <button onClick={() => setToast(null)} className="opacity-70 hover:opacity-100">
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        )}

        {/* Collapsible Quick Start Guide */}
        {showGuide && (
          <section className="rounded-2xl border border-amber-500/25 bg-gradient-to-br from-amber-500/10 via-slate-900/80 to-slate-900/90 p-5">
            <div className="flex items-start justify-between gap-4">
              <div className="flex items-center gap-2.5">
                <HelpCircle className="h-5 w-5 text-amber-400" />
                <div>
                  <h2 className="text-sm font-semibold text-white">Quick Start Guide — How to use PingLantern</h2>
                  <p className="text-xs text-slate-400">
                    Get live uptime, IP reachability, and SSL expiration alerts running in 3 simple steps.
                  </p>
                </div>
              </div>
              <button
                onClick={() => setShowGuide(false)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
                title="Hide guide"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 grid gap-3 sm:grid-cols-3">
              <div className="rounded-xl border border-slate-800/80 bg-slate-950/60 p-3.5">
                <span className="text-[11px] font-bold uppercase tracking-wider text-amber-400">1. Add Targets</span>
                <p className="mt-1 text-xs text-slate-300">
                  Choose <strong>HTTP(S)</strong> for websites/APIs (with SSL expiry checks), <strong>TCP</strong> for{' '}
                  <code className="text-amber-300">IP:Port</code> (SSH, DBs), or <strong>ICMP Ping</strong> for raw IPs like{' '}
                  <code className="text-amber-300">1.1.1.1</code>.
                </p>
              </div>
              <div className="rounded-xl border border-slate-800/80 bg-slate-950/60 p-3.5">
                <span className="text-[11px] font-bold uppercase tracking-wider text-amber-400">2. Connect Alerts</span>
                <p className="mt-1 text-xs text-slate-300">
                  Open <strong>Alert Channels</strong> to plug in Discord, Telegram, Resend Email, or an HMAC Webhook — then click{' '}
                  <strong>Test</strong> to confirm instant delivery.
                </p>
              </div>
              <div className="rounded-xl border border-slate-800/80 bg-slate-950/60 p-3.5">
                <span className="text-[11px] font-bold uppercase tracking-wider text-amber-400">3. Share &amp; Observe</span>
                <p className="mt-1 text-xs text-slate-300">
                  Any monitor marked <strong>Public</strong> appears automatically on the Status Page (<code className="text-amber-300">/</code>), and Prometheus metrics are exposed at <code className="text-amber-300">/metrics</code>.
                </p>
              </div>
            </div>
          </section>
        )}

        {/* KPI Overview Strip */}
        <section className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="rounded-xl border border-slate-800/90 bg-slate-900/60 p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Total Monitors</p>
            <p className="mt-1 text-2xl font-bold text-white">{monitors.length}</p>
          </div>
          <div className="rounded-xl border border-slate-800/90 bg-slate-900/60 p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Healthy (Up)</p>
            <p className="mt-1 text-2xl font-bold text-emerald-400">{upCount}</p>
          </div>
          <div className="rounded-xl border border-slate-800/90 bg-slate-900/60 p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Down / Alerting</p>
            <p className={`mt-1 text-2xl font-bold ${downCount > 0 ? 'text-rose-400' : 'text-slate-300'}`}>
              {downCount}
            </p>
          </div>
          <div className="rounded-xl border border-slate-800/90 bg-slate-900/60 p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-slate-400">Alert Channels</p>
            <p className="mt-1 text-2xl font-bold text-amber-300">{channels.length}</p>
          </div>
        </section>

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
              className={`inline-flex items-center gap-2 rounded-lg px-3.5 py-2 text-xs font-semibold transition ${
                tab === id
                  ? 'bg-amber-500 text-slate-950 shadow-md shadow-amber-500/20'
                  : 'border border-slate-800 bg-slate-900/70 text-slate-300 hover:bg-slate-800 hover:text-white'
              }`}
            >
              <Icon className="h-4 w-4" />
              {label}
            </button>
          ))}
        </div>

        {/* MONITORS TAB */}
        {tab === 'monitors' && (
          <div className="grid gap-6 lg:grid-cols-12">
            <form
              onSubmit={(e) => void handleSaveMonitor(e)}
              className="space-y-4 rounded-2xl border border-slate-800/90 bg-slate-900/70 p-5 shadow-lg lg:col-span-5"
            >
              <div className="flex items-center justify-between">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
                  {editingId ? <Pencil className="h-4 w-4 text-amber-400" /> : <Plus className="h-4 w-4 text-amber-400" />}
                  {editingId ? 'Edit Monitor' : 'Add New Monitor'}
                </h2>
                {editingId && (
                  <button
                    type="button"
                    onClick={resetMonitorForm}
                    className="text-xs text-slate-400 hover:text-white"
                  >
                    Cancel edit
                  </button>
                )}
              </div>

              {/* Monitor Type Selector */}
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-300">
                  Check Type
                </label>
                <div className="grid grid-cols-3 gap-1.5">
                  {(['http', 'tcp', 'ping'] as const).map((t) => {
                    const meta = MONITOR_TYPE_META[t];
                    const Icon = meta.icon;
                    const active = mType === t;
                    return (
                      <button
                        key={t}
                        type="button"
                        onClick={() => handleTypeChange(t)}
                        className={`flex items-center justify-center gap-1.5 rounded-lg border px-2 py-2 text-xs font-medium transition ${
                          active
                            ? 'border-amber-500/60 bg-amber-500/15 text-amber-300'
                            : 'border-slate-800 bg-slate-950/70 text-slate-400 hover:border-slate-700 hover:text-slate-200'
                        }`}
                      >
                        <Icon className="h-3.5 w-3.5" />
                        {meta.short}
                      </button>
                    );
                  })}
                </div>
                <p className="mt-1.5 text-[11px] leading-relaxed text-slate-400">{activeMeta.hint}</p>
              </div>

              <div>
                <label htmlFor="m-name" className="mb-1 block text-xs font-medium text-slate-300">
                  Monitor Name
                </label>
                <input
                  id="m-name"
                  required
                  placeholder="e.g. EducaDOR API, Main VPS SSH, Cloudflare DNS"
                  value={mName}
                  onChange={(e) => setMName(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                />
                <p className="mt-1 text-[11px] text-slate-500">
                  Friendly label displayed on your Status Page and inside alert messages.
                </p>
              </div>

              <div>
                <label htmlFor="m-url" className="mb-1 block text-xs font-medium text-slate-300">
                  {activeMeta.targetLabel}
                </label>
                <input
                  id="m-url"
                  required
                  type={mType === 'http' ? 'url' : 'text'}
                  placeholder={activeMeta.placeholder}
                  value={mURL}
                  onChange={(e) => setMURL(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                />
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label htmlFor="m-group" className="mb-1 block text-xs font-medium text-slate-300">
                    Group / Category
                  </label>
                  <input
                    id="m-group"
                    placeholder="Production"
                    value={mGroup}
                    onChange={(e) => setMGroup(e.target.value)}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                  />
                  <p className="mt-1 text-[11px] text-slate-500">Groups services on status page.</p>
                </div>

                <div>
                  <label htmlFor="m-interval" className="mb-1 block text-xs font-medium text-slate-300">
                    Check Interval (sec)
                  </label>
                  <input
                    id="m-interval"
                    type="number"
                    min={10}
                    value={mInterval}
                    onChange={(e) => setMInterval(Number(e.target.value))}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                  />
                  <p className="mt-1 text-[11px] text-slate-500">How often to probe (min 10s).</p>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label htmlFor="m-timeout" className="mb-1 block text-xs font-medium text-slate-300">
                    Timeout (sec)
                  </label>
                  <input
                    id="m-timeout"
                    type="number"
                    min={1}
                    max={60}
                    value={mTimeout}
                    onChange={(e) => setMTimeout(Number(e.target.value))}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                  />
                  <p className="mt-1 text-[11px] text-slate-500">Max wait before failing.</p>
                </div>

                <div>
                  <label htmlFor="m-retries" className="mb-1 block text-xs font-medium text-slate-300">
                    Retries Before Alert
                  </label>
                  <input
                    id="m-retries"
                    type="number"
                    min={0}
                    max={5}
                    value={mRetries}
                    onChange={(e) => setMRetries(Number(e.target.value))}
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                  />
                  <p className="mt-1 text-[11px] text-slate-500">Extra failures to avoid false alarms.</p>
                </div>
              </div>

              {mType === 'http' && (
                <div className="grid grid-cols-2 gap-3 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3">
                  <div>
                    <label htmlFor="m-expected" className="mb-1 block text-xs font-medium text-slate-300">
                      Expected HTTP Status
                    </label>
                    <input
                      id="m-expected"
                      type="number"
                      min={100}
                      max={599}
                      value={mExpected}
                      onChange={(e) => setMExpected(Number(e.target.value))}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                    <p className="mt-1 text-[11px] text-slate-500">Usually 200 (OK).</p>
                  </div>
                  <div>
                    <label htmlFor="m-keyword" className="mb-1 block text-xs font-medium text-slate-300">
                      Body Keyword (optional)
                    </label>
                    <input
                      id="m-keyword"
                      placeholder='e.g. "status":"ok"'
                      value={mKeyword}
                      onChange={(e) => setMKeyword(e.target.value)}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                    <p className="mt-1 text-[11px] text-slate-500">Alert if missing in body.</p>
                  </div>
                </div>
              )}

              <div className="space-y-2 rounded-xl border border-slate-800/80 bg-slate-950/40 p-3 text-xs">
                {mType === 'http' && (
                  <label className="flex cursor-pointer items-center justify-between gap-2">
                    <span className="text-slate-300">Monitor SSL Certificate Expiry</span>
                    <input
                      type="checkbox"
                      checked={mCheckSSL}
                      onChange={(e) => setMCheckSSL(e.target.checked)}
                      className="h-4 w-4 accent-amber-500"
                    />
                  </label>
                )}
                <label className="flex cursor-pointer items-center justify-between gap-2">
                  <span className="text-slate-300">Show on Public Status Page</span>
                  <input
                    type="checkbox"
                    checked={mPublic}
                    onChange={(e) => setMPublic(e.target.checked)}
                    className="h-4 w-4 accent-amber-500"
                  />
                </label>
                <label className="flex cursor-pointer items-center justify-between gap-2">
                  <span className="text-slate-300">Monitoring Enabled</span>
                  <input
                    type="checkbox"
                    checked={mEnabled}
                    onChange={(e) => setMEnabled(e.target.checked)}
                    className="h-4 w-4 accent-amber-500"
                  />
                </label>
              </div>

              <button
                type="submit"
                className="w-full rounded-lg bg-amber-500 py-2.5 text-xs font-semibold text-slate-950 shadow-md shadow-amber-500/15 transition hover:bg-amber-400"
              >
                {editingId ? 'Save Monitor Changes' : 'Create Monitor'}
              </button>
            </form>

            {/* Monitor list */}
            <div className="space-y-3 lg:col-span-7">
              {monitors.length === 0 ? (
                <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-10 text-center">
                  <Activity className="mx-auto mb-3 h-7 w-7 text-slate-600" />
                  <p className="text-sm font-medium text-slate-200">No monitors yet</p>
                  <p className="mt-1 text-xs text-slate-400">
                    Use the form on the left to add your first website, API, TCP IP:Port, or ICMP Ping target.
                  </p>
                </div>
              ) : (
                monitors.map((m) => {
                  const sslDays = daysUntil(m.ssl_expires_at);
                  const meta = MONITOR_TYPE_META[m.type || 'http'];
                  return (
                    <div
                      key={m.id}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800/90 bg-slate-900/60 p-4 transition hover:border-slate-700"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span
                            className={`h-2.5 w-2.5 rounded-full ${
                              !m.enabled
                                ? 'bg-slate-600'
                                : m.current_status === 'up'
                                  ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.7)]'
                                  : m.current_status === 'down'
                                    ? 'bg-rose-500 shadow-[0_0_8px_rgba(244,63,94,0.7)]'
                                    : 'bg-slate-500'
                            }`}
                          />
                          <button
                            onClick={() => void inspectChecks(m)}
                            className="truncate text-sm font-semibold text-white hover:text-amber-300"
                          >
                            {m.name}
                          </button>
                          <span className="rounded border border-slate-700 bg-slate-800/80 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-amber-300">
                            {meta.short}
                          </span>
                          <span className="rounded bg-slate-800 px-2 py-0.5 text-[10px] text-slate-400">
                            {m.group_name}
                          </span>
                          {!m.public && (
                            <span className="rounded bg-slate-800 px-2 py-0.5 text-[10px] text-slate-400">
                              Private
                            </span>
                          )}
                        </div>
                        <p className="mt-1 truncate font-mono text-xs text-slate-400">{m.url}</p>
                        <div className="mt-1.5 flex flex-wrap gap-3 text-[11px] text-slate-500">
                          <span>Every {m.interval_seconds}s</span>
                          <span>
                            Last: <strong className="text-slate-300">{m.last_latency_ms}ms</strong>
                            {m.type === 'http' && m.last_status_code > 0 ? ` (HTTP ${m.last_status_code})` : ''}
                          </span>
                          {sslDays !== null && <span className="text-emerald-400/90">SSL: {sslDays}d left</span>}
                          {m.last_error && <span className="text-rose-400">{m.last_error}</span>}
                        </div>
                      </div>

                      <div className="flex items-center gap-1.5">
                        <button
                          title="Run probe now"
                          onClick={() =>
                            void api.checkMonitorNow(m.id).then(() => {
                              notify(`Checked "${m.name}"`);
                              return refreshAll();
                            })
                          }
                          className="rounded-lg border border-slate-700 p-2 text-slate-300 hover:bg-slate-800 hover:text-amber-300"
                        >
                          <Play className="h-3.5 w-3.5" />
                        </button>
                        <button
                          title="Edit monitor"
                          onClick={() => startEditMonitor(m)}
                          className="rounded-lg border border-slate-700 p-2 text-slate-300 hover:bg-slate-800 hover:text-sky-300"
                        >
                          <Pencil className="h-3.5 w-3.5" />
                        </button>
                        <button
                          title="Delete monitor"
                          onClick={() =>
                            void api.deleteMonitor(m.id).then(() => {
                              notify(`Deleted "${m.name}"`);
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
                })
              )}

              {selectedChecks && (
                <div className="rounded-2xl border border-amber-500/25 bg-slate-900/90 p-4">
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="text-xs font-semibold text-amber-300">
                      Recent Probe History — {selectedChecks.monitor.name}
                    </h3>
                    <button
                      onClick={() => setSelectedChecks(null)}
                      className="text-xs text-slate-400 hover:text-white"
                    >
                      Close
                    </button>
                  </div>
                  <div className="max-h-60 overflow-y-auto text-xs">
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
                            <td className="font-mono">{c.latency_ms}ms</td>
                            <td className="font-mono text-slate-500">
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
          <div className="grid gap-6 lg:grid-cols-12">
            <form
              onSubmit={(e) => void handleSaveChannel(e)}
              className="space-y-4 rounded-2xl border border-slate-800/90 bg-slate-900/70 p-5 lg:col-span-5"
            >
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold text-white">
                  {editingChannelId ? 'Edit Notification Channel' : 'Add Notification Channel'}
                </h2>
                {editingChannelId && (
                  <button
                    type="button"
                    onClick={resetChannelForm}
                    className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-white"
                  >
                    <X className="h-3.5 w-3.5" />
                    Cancel
                  </button>
                )}
              </div>

              <div>
                <label htmlFor="c-name" className="mb-1 block text-xs font-medium text-slate-300">
                  Channel Name
                </label>
                <input
                  id="c-name"
                  required
                  placeholder="e.g. Ops Discord, Personal Telegram"
                  value={cName}
                  onChange={(e) => setCName(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                />
              </div>

              <div>
                <label htmlFor="c-type" className="mb-1 block text-xs font-medium text-slate-300">
                  Provider
                </label>
                <select
                  id="c-type"
                  value={cType}
                  onChange={(e) => {
                    setCType(e.target.value as typeof cType);
                    setCConfig({});
                  }}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                >
                  <option value="discord">Discord Webhook</option>
                  <option value="telegram">Telegram Bot API</option>
                  <option value="resend">Resend Transactional Email</option>
                  <option value="webhook">Generic HMAC-SHA256 Webhook</option>
                </select>
              </div>

              {cType === 'discord' && (
                <div>
                  <label htmlFor="c-dc" className="mb-1 block text-xs font-medium text-slate-300">
                    Discord Webhook URL
                  </label>
                  <div className="relative">
                    <input
                      id="c-dc"
                      required={!editingChannelId}
                      type={showChannelSecret ? 'text' : 'password'}
                      placeholder={
                        editingChannelId
                          ? 'Leave blank to keep saved webhook URL'
                          : 'https://discord.com/api/webhooks/...'
                      }
                      value={cConfig.webhook_url ?? ''}
                      onChange={(e) => setCConfig({ webhook_url: e.target.value })}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 py-2 pl-3 pr-9 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                    <button
                      type="button"
                      onClick={() => setShowChannelSecret((v) => !v)}
                      title={showChannelSecret ? 'Hide secret' : 'Show while typing'}
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                    >
                      {showChannelSecret ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
                    </button>
                  </div>
                  <p className="mt-1.5 flex items-start gap-1.5 text-[11px] text-slate-400">
                    <Info className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-400" />
                    In Discord: Channel Settings → Integrations → Webhooks → New Webhook → Copy URL.
                  </p>
                </div>
              )}

              {cType === 'telegram' && (
                <div className="space-y-3">
                  <div>
                    <label htmlFor="c-tg-token" className="mb-1 block text-xs font-medium text-slate-300">
                      Bot Token
                    </label>
                    <div className="relative">
                      <input
                        id="c-tg-token"
                        required={!editingChannelId}
                        type={showChannelSecret ? 'text' : 'password'}
                        placeholder={
                          editingChannelId
                            ? 'Leave blank to keep saved bot token'
                            : '123456789:ABCdefGHIjklMNO...'
                        }
                        value={cConfig.bot_token ?? ''}
                        onChange={(e) => setCConfig({ ...cConfig, bot_token: e.target.value })}
                        className="w-full rounded-lg border border-slate-700 bg-slate-950 py-2 pl-3 pr-9 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowChannelSecret((v) => !v)}
                        title={showChannelSecret ? 'Hide secret' : 'Show while typing'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                      >
                        {showChannelSecret ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
                      </button>
                    </div>
                  </div>
                  <div>
                    <label htmlFor="c-tg-chat" className="mb-1 block text-xs font-medium text-slate-300">
                      Chat ID
                    </label>
                    <input
                      id="c-tg-chat"
                      required
                      placeholder="e.g. 123456789 or -1001234567890"
                      value={cConfig.chat_id ?? ''}
                      onChange={(e) => setCConfig({ ...cConfig, chat_id: e.target.value })}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                  </div>
                  <p className="flex items-start gap-1.5 text-[11px] text-slate-400">
                    <Info className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-400" />
                    Create a bot with @BotFather for the token, send it a message, then fetch your Chat ID via @userinfobot.
                  </p>
                </div>
              )}

              {cType === 'resend' && (
                <div className="space-y-3">
                  <div>
                    <label htmlFor="c-re-key" className="mb-1 block text-xs font-medium text-slate-300">
                      Resend API Key
                    </label>
                    <div className="relative">
                      <input
                        id="c-re-key"
                        required={!editingChannelId}
                        type={showChannelSecret ? 'text' : 'password'}
                        placeholder={editingChannelId ? 'Leave blank to keep saved API key' : 're_...'}
                        value={cConfig.api_key ?? ''}
                        onChange={(e) => setCConfig({ ...cConfig, api_key: e.target.value })}
                        className="w-full rounded-lg border border-slate-700 bg-slate-950 py-2 pl-3 pr-9 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowChannelSecret((v) => !v)}
                        title={showChannelSecret ? 'Hide secret' : 'Show while typing'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                      >
                        {showChannelSecret ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
                      </button>
                    </div>
                  </div>
                  <div>
                    <label htmlFor="c-re-from" className="mb-1 block text-xs font-medium text-slate-300">
                      Sender Address (From)
                    </label>
                    <input
                      id="c-re-from"
                      required
                      placeholder="PingLantern <alerts@yourdomain.com>"
                      value={cConfig.from ?? ''}
                      onChange={(e) => setCConfig({ ...cConfig, from: e.target.value })}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                  </div>
                  <div>
                    <label htmlFor="c-re-to" className="mb-1 block text-xs font-medium text-slate-300">
                      Recipient(s) (To)
                    </label>
                    <input
                      id="c-re-to"
                      required
                      placeholder="you@domain.com, team@domain.com"
                      value={cConfig.to ?? ''}
                      onChange={(e) => setCConfig({ ...cConfig, to: e.target.value })}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                  </div>
                </div>
              )}

              {cType === 'webhook' && (
                <div className="space-y-3">
                  <div>
                    <label htmlFor="c-wh-url" className="mb-1 block text-xs font-medium text-slate-300">
                      Destination URL
                    </label>
                    <input
                      id="c-wh-url"
                      required
                      type="url"
                      placeholder="https://hooks.example.com/pinglantern"
                      value={cConfig.url ?? ''}
                      onChange={(e) => setCConfig({ ...cConfig, url: e.target.value })}
                      className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                    />
                  </div>
                  <div>
                    <label htmlFor="c-wh-secret" className="mb-1 block text-xs font-medium text-slate-300">
                      HMAC-SHA256 Signing Secret (optional)
                    </label>
                    <div className="relative">
                      <input
                        id="c-wh-secret"
                        type={showChannelSecret ? 'text' : 'password'}
                        placeholder={
                          editingChannelId
                            ? 'Leave blank to keep saved signing secret'
                            : 'Sent in X-PingLantern-Signature header'
                        }
                        value={cConfig.secret ?? ''}
                        onChange={(e) => setCConfig({ ...cConfig, secret: e.target.value })}
                        className="w-full rounded-lg border border-slate-700 bg-slate-950 py-2 pl-3 pr-9 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setShowChannelSecret((v) => !v)}
                        title={showChannelSecret ? 'Hide secret' : 'Show while typing'}
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                      >
                        {showChannelSecret ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
                      </button>
                    </div>
                  </div>
                </div>
              )}

              <button
                type="submit"
                className="w-full rounded-lg bg-amber-500 py-2.5 text-xs font-semibold text-slate-950 shadow-md shadow-amber-500/15 hover:bg-amber-400"
              >
                {editingChannelId ? 'Update Channel' : 'Save Channel'}
              </button>
            </form>

            <div className="space-y-3 lg:col-span-7">
              {channels.length === 0 ? (
                <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-10 text-center">
                  <Bell className="mx-auto mb-3 h-7 w-7 text-slate-600" />
                  <p className="text-sm font-medium text-slate-200">No alert channels configured</p>
                  <p className="mt-1 text-xs text-slate-400">
                    Add Discord, Telegram, Resend Email, or a Webhook so PingLantern notifies you on outages &amp; SSL expiry.
                  </p>
                </div>
              ) : (
                channels.map((ch) => (
                  <div
                    key={ch.id}
                    className="flex items-center justify-between rounded-2xl border border-slate-800/90 bg-slate-900/60 p-4"
                  >
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="font-semibold text-white">{ch.name}</span>
                        <span className="rounded bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold uppercase text-amber-300">
                          {ch.type}
                        </span>
                      </div>
                      <p className="mt-1 text-xs text-slate-500">
                        Added {new Date(ch.created_at).toLocaleString()}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      <button
                        onClick={() => startEditChannel(ch)}
                        title="Edit channel"
                        className="rounded-lg border border-slate-700 p-2 text-slate-400 hover:text-amber-300"
                      >
                        <Pencil className="h-3.5 w-3.5" />
                      </button>
                      <button
                        onClick={() =>
                          void api
                            .testChannel(ch.id)
                            .then(() => notify(`Test alert sent to "${ch.name}"`))
                            .catch((e: Error) => notify(`Test failed: ${e.message}`, 'err'))
                        }
                        className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
                      >
                        <Send className="h-3.5 w-3.5" />
                        Send Test
                      </button>
                      <button
                        onClick={() =>
                          void api.deleteChannel(ch.id).then(() => {
                            if (editingChannelId === ch.id) resetChannelForm();
                            notify(`Deleted "${ch.name}"`);
                            return refreshAll();
                          })
                        }
                        className="rounded-lg border border-slate-700 p-2 text-slate-400 hover:text-rose-400"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        )}

        {/* INCIDENTS TAB */}
        {tab === 'incidents' && (
          <div className="space-y-2.5">
            {incidents.length === 0 ? (
              <div className="rounded-2xl border border-slate-800/80 bg-slate-900/40 p-8 text-center text-sm text-slate-400">
                No incidents recorded yet.
              </div>
            ) : (
              incidents.map((inc) => (
                <div
                  key={inc.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-800/90 bg-slate-900/60 p-4"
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
              ))
            )}
          </div>
        )}

        {/* OPERATIONS TAB */}
        {tab === 'ops' && (
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-3 rounded-2xl border border-slate-800/90 bg-slate-900/60 p-5">
              <h2 className="text-sm font-semibold text-white">SQLite Snapshot Backup (S3 / Cloudflare R2)</h2>
              <p className="text-xs leading-relaxed text-slate-400">
                Runs a consistent <code className="text-amber-300">VACUUM INTO</code> snapshot, compresses it with gzip,
                and uploads it to your configured S3/R2 bucket while pruning old snapshots automatically.
              </p>
              <button
                onClick={() =>
                  void api
                    .runBackup()
                    .then((res) => notify(`Snapshot uploaded: ${res.key}`))
                    .catch((e: Error) => notify(`Backup error: ${e.message}`, 'err'))
                }
                className="inline-flex items-center gap-2 rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
              >
                <DatabaseBackup className="h-4 w-4" />
                Run Snapshot Now
              </button>
            </div>

            <div className="space-y-3 rounded-2xl border border-slate-800/90 bg-slate-900/60 p-5">
              <h2 className="text-sm font-semibold text-white">Observability &amp; Health Endpoints</h2>
              <p className="text-xs text-slate-400">
                Ready for Kubernetes/Docker healthchecks and Prometheus scraping.
              </p>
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
