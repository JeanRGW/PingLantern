interface BrandLogoProps {
  size?: number;
  showWordmark?: boolean;
  subtitle?: string;
  badge?: string;
}

export function BrandIcon({ size = 36 }: { size?: number }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 64 64"
      width={size}
      height={size}
      fill="none"
      aria-hidden="true"
      className="shrink-0 drop-shadow-[0_0_12px_rgba(245,158,11,0.22)]"
    >
      <defs>
        <linearGradient id="pl-brand-bg" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#1E293B" />
          <stop offset="100%" stopColor="#0B1120" />
        </linearGradient>
        <radialGradient id="pl-brand-glow" cx="50%" cy="52%" r="42%">
          <stop offset="0%" stopColor="#FDE68A" stopOpacity="0.95" />
          <stop offset="45%" stopColor="#F59E0B" stopOpacity="0.6" />
          <stop offset="100%" stopColor="#F59E0B" stopOpacity="0" />
        </radialGradient>
        <linearGradient id="pl-brand-amber" x1="32" y1="18" x2="32" y2="48" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#FDE68A" />
          <stop offset="55%" stopColor="#F59E0B" />
          <stop offset="100%" stopColor="#D97706" />
        </linearGradient>
      </defs>
      <rect x="2" y="2" width="60" height="60" rx="15" fill="url(#pl-brand-bg)" stroke="#334155" strokeWidth="1.5" />
      <circle cx="32" cy="34" r="21" fill="url(#pl-brand-glow)" />
      <path d="M16 26.5C13.2 29.8 13.2 37.2 16 40.5" stroke="#F59E0B" strokeWidth="2.2" strokeLinecap="round" opacity="0.65" />
      <path d="M11.5 22.5C7.2 27.6 7.2 39.4 11.5 44.5" stroke="#F59E0B" strokeWidth="1.8" strokeLinecap="round" opacity="0.32" />
      <path d="M48 26.5C50.8 29.8 50.8 37.2 48 40.5" stroke="#F59E0B" strokeWidth="2.2" strokeLinecap="round" opacity="0.65" />
      <path d="M52.5 22.5C56.8 27.6 56.8 39.4 52.5 44.5" stroke="#F59E0B" strokeWidth="1.8" strokeLinecap="round" opacity="0.32" />
      <path d="M27 15C27 12.2 29.2 10 32 10C34.8 10 37 12.2 37 15" stroke="#94A3B8" strokeWidth="2.2" strokeLinecap="round" />
      <path d="M22 19.5C22 17.6 24.5 16 32 16C39.5 16 42 17.6 42 19.5V21H22V19.5Z" fill="#CBD5E1" />
      <rect x="23" y="21" width="18" height="24" rx="4" fill="#0F172A" stroke="#CBD5E1" strokeWidth="2.2" />
      <path d="M32 25.5C35.2 29.3 36.2 32.1 36.2 35C36.2 37.6 34.3 39.8 32 39.8C29.7 39.8 27.8 37.6 27.8 35C27.8 32.1 28.8 29.3 32 25.5Z" fill="url(#pl-brand-amber)" />
      <circle cx="32" cy="35" r="2.2" fill="#FFFBEB" />
      <rect x="20.5" y="45" width="23" height="4.5" rx="2.25" fill="#CBD5E1" />
      <rect x="25" y="49.5" width="14" height="2.5" rx="1.25" fill="#64748B" />
    </svg>
  );
}

export function BrandLogo({ size = 38, showWordmark = true, subtitle, badge }: BrandLogoProps) {
  return (
    <div className="flex items-center gap-3">
      <BrandIcon size={size} />
      {showWordmark && (
        <div>
          <div className="flex items-center gap-2">
            <span className="text-lg font-bold tracking-tight text-white">
              Ping<span className="text-amber-400">Lantern</span>
            </span>
            {badge && (
              <span className="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-amber-300">
                {badge}
              </span>
            )}
          </div>
          {subtitle && <p className="text-xs text-slate-400">{subtitle}</p>}
        </div>
      )}
    </div>
  );
}
