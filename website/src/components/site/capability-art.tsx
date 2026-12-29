"use client";

const c = {
  primary: "hsl(var(--primary))",
  primarySoft: "hsl(var(--primary) / 0.12)",
  primaryMid: "hsl(var(--primary) / 0.3)",
  fg: "hsl(var(--foreground))",
  muted: "hsl(var(--muted-foreground) / 0.45)",
  mutedSoft: "hsl(var(--muted-foreground) / 0.14)",
  border: "hsl(var(--border))",
  card: "hsl(var(--card))",
  green: "#10b981",
  red: "#ef4444",
  amber: "#f59e0b",
  violet: "#8b5cf6",
};

function Frame({ children }: { children: React.ReactNode }) {
  return (
    <svg viewBox="0 0 160 88" className="h-[92px] w-full" aria-hidden>
      <rect
        x="1"
        y="1"
        width="158"
        height="86"
        rx="12"
        style={{ fill: "hsl(var(--muted) / 0.28)", stroke: c.border }}
        strokeWidth="1"
      />
      {children}
    </svg>
  );
}

function QuickJumpArt() {
  return (
    <Frame>
      <rect x="14" y="11" width="132" height="22" rx="8" style={{ fill: c.card, stroke: c.primaryMid }} strokeWidth="1.2" />
      <circle cx="27" cy="22" r="4" fill="none" style={{ stroke: c.primary }} strokeWidth="1.6" />
      <path d="M30 25l3.5 3.5" style={{ stroke: c.primary }} strokeWidth="1.6" strokeLinecap="round" />
      <rect x="39" y="20.5" width="38" height="3" rx="1.5" style={{ fill: c.fg }} opacity="0.75" />
      <rect x="114" y="15" width="24" height="14" rx="4" style={{ fill: c.mutedSoft, stroke: c.border }} />
      <text x="126" y="24.5" textAnchor="middle" fontSize="7" fontWeight="600" style={{ fill: c.muted }}>⌘K</text>
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <rect
            x="14"
            y={40 + i * 13}
            width="132"
            height="10"
            rx="4"
            style={{ fill: i === 0 ? c.primarySoft : c.card, stroke: i === 0 ? c.primaryMid : c.border }}
          />
          <rect x="20" y={43 + i * 13} width="5" height="4" rx="1" style={{ fill: i === 0 ? c.primary : c.muted }} />
          <rect x="30" y={43.5 + i * 13} width={54 - i * 10} height="3" rx="1.5" style={{ fill: i === 0 ? c.primary : c.muted }} opacity={i === 0 ? 0.85 : 0.55} />
        </g>
      ))}
    </Frame>
  );
}

function HistoryArt() {
  return (
    <Frame>
      <path d="M30 16v56" style={{ stroke: c.border }} strokeWidth="1.5" strokeDasharray="2 3" />
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <circle cx="30" cy={24 + i * 20} r="3.2" style={{ fill: i === 0 ? c.primary : c.card, stroke: i === 0 ? c.primary : c.muted }} strokeWidth="1.4" />
          <rect x="42" y={17 + i * 20} width="76" height="13" rx="4.5" style={{ fill: c.card, stroke: c.border }} />
          <rect x="49" y={21.5 + i * 20} width={38 - i * 6} height="3" rx="1.5" style={{ fill: i === 0 ? c.fg : c.muted }} opacity={i === 0 ? 0.7 : 0.55} />
          <rect x="92" y={21.5 + i * 20} width="18" height="3" rx="1.5" style={{ fill: c.mutedSoft }} />
        </g>
      ))}
      <path d="M140 20a10 10 0 1 0 2.6 8.6" fill="none" style={{ stroke: c.primary }} strokeWidth="1.8" strokeLinecap="round" />
      <path d="M139.5 14.5v6h6" fill="none" style={{ stroke: c.primary }} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </Frame>
  );
}

function DevModeArt() {
  return (
    <Frame>
      <rect x="14" y="10" width="42" height="13" rx="6.5" style={{ fill: c.primarySoft, stroke: c.primaryMid }} />
      <circle cx="22" cy="16.5" r="2.2" style={{ fill: c.primary }} />
      <rect x="28" y="15" width="20" height="3" rx="1.5" style={{ fill: c.primary }} opacity="0.8" />
      <rect x="14" y="29" width="132" height="47" rx="8" style={{ fill: c.card, stroke: c.border }} />
      <rect x="20" y="36" width="120" height="9" rx="2.5" style={{ fill: c.green }} opacity="0.13" />
      <text x="23" y="43" fontSize="7" fontWeight="700" style={{ fill: c.green }}>+</text>
      <rect x="31" y="39.5" width="64" height="2.5" rx="1.25" style={{ fill: c.green }} opacity="0.75" />
      <rect x="20" y="47" width="120" height="9" rx="2.5" style={{ fill: c.red }} opacity="0.12" />
      <text x="23" y="54" fontSize="7" fontWeight="700" style={{ fill: c.red }}>−</text>
      <rect x="31" y="50.5" width="46" height="2.5" rx="1.25" style={{ fill: c.red }} opacity="0.7" />
      <rect x="20" y="58" width="120" height="9" rx="2.5" style={{ fill: c.green }} opacity="0.13" />
      <text x="23" y="65" fontSize="7" fontWeight="700" style={{ fill: c.green }}>+</text>
      <rect x="31" y="61.5" width="82" height="2.5" rx="1.25" style={{ fill: c.green }} opacity="0.75" />
    </Frame>
  );
}

function StagingArt() {
  return (
    <Frame>
      {[0, 1].map((i) => (
        <g key={i}>
          <rect x="18" y={12 + i * 14} width="124" height="10" rx="4" style={{ fill: c.card, stroke: c.border }} />
          <rect x="24" y={15 + i * 14} width="5" height="4" rx="1" style={{ fill: i === 0 ? c.primary : c.muted }} />
          <rect x="34" y={15.5 + i * 14} width={48 - i * 12} height="3" rx="1.5" style={{ fill: c.muted }} />
        </g>
      ))}
      <path d="M80 37v14" style={{ stroke: c.primary }} strokeWidth="1.5" strokeDasharray="2 3" strokeLinecap="round" />
      <path d="M75.5 48l4.5 5 4.5-5" fill="none" style={{ stroke: c.primary }} strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
      <rect x="14" y="56" width="132" height="22" rx="8" style={{ fill: c.primarySoft, stroke: c.primaryMid }} />
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <rect x={21 + i * 42} y="61" width="36" height="12" rx="4" style={{ fill: c.card, stroke: c.border }} />
          <rect x={25 + i * 42} y="65" width="14" height="3" rx="1.5" style={{ fill: c.muted }} />
          <circle cx={50 + i * 42} cy="67" r="3.2" style={{ fill: c.primary }} />
          <path d={`M${48.6 + i * 42} 67l1 1 1.8-2`} fill="none" stroke="white" strokeWidth="1" strokeLinecap="round" strokeLinejoin="round" />
        </g>
      ))}
    </Frame>
  );
}

function WorkspacesArt() {
  return (
    <Frame>
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <rect x="14" y={14 + i * 21} width="38" height="15" rx="4.5" style={{ fill: c.card, stroke: c.border }} />
          <path d={`M20 ${20 + i * 21}h5l1.5 1.8h5v5.2h-11.5z`} style={{ fill: c.primary }} opacity="0.85" />
          <rect x="34" y={20 + i * 21} width="12" height="2.5" rx="1.25" style={{ fill: c.muted }} />
          <path d={`M52 ${21.5 + i * 21}C66 ${21.5 + i * 21} 68 44 86 44`} fill="none" style={{ stroke: c.primary }} strokeWidth="1.3" opacity={0.55 + i * 0.15} />
        </g>
      ))}
      <rect x="88" y="26" width="58" height="36" rx="9" style={{ fill: c.primarySoft, stroke: c.primaryMid }} strokeWidth="1.2" />
      <path d="M103 37h9l2.5 3h11v12h-22.5z" style={{ fill: c.primary }} opacity="0.9" />
      <circle cx="117" cy="44" r="5" fill="none" style={{ stroke: c.card }} strokeWidth="1.4" opacity="0.8" />
      <path d="M117 41.5v5M114.5 44h5" style={{ stroke: c.card }} strokeWidth="1.4" strokeLinecap="round" />
    </Frame>
  );
}

function CommandPanelArt() {
  return (
    <Frame>
      <rect x="14" y="11" width="132" height="66" rx="9" fill="#0b1020" />
      <circle cx="22" cy="19" r="1.8" fill="#ff5f57" />
      <circle cx="28" cy="19" r="1.8" fill="#febc2e" />
      <circle cx="34" cy="19" r="1.8" fill="#28c840" />
      <path d="M14 26h132" stroke="white" strokeOpacity="0.08" />
      <text x="22" y="39" fontSize="8" fontWeight="700" fill="#60a5fa" fontFamily="ui-monospace, monospace">$</text>
      <rect x="32" y="33" width="42" height="3.5" rx="1.75" fill="#e2e8f0" opacity="0.85" />
      <rect x="22" y="45" width="76" height="3" rx="1.5" fill="#94a3b8" opacity="0.55" />
      <rect x="22" y="53" width="56" height="3" rx="1.5" fill="#94a3b8" opacity="0.45" />
      <rect x="22" y="61" width="34" height="3" rx="1.5" fill="#34d399" opacity="0.7" />
      <rect x="60" y="59" width="5" height="9" rx="1" fill="#60a5fa" />
    </Frame>
  );
}

function SyncArt() {
  return (
    <Frame>
      <rect x="14" y="28" width="44" height="34" rx="8" style={{ fill: c.card, stroke: c.border }} />
      <path d="M28 39h8l2 2.5h8v11H28z" style={{ fill: c.primary }} opacity="0.85" />
      <rect x="102" y="28" width="44" height="34" rx="8" style={{ fill: c.card, stroke: c.border }} />
      <path d="M116 39h8l2 2.5h8v11h-18z" style={{ fill: c.muted }} opacity="0.9" />
      <path d="M62 34h34" fill="none" style={{ stroke: c.primary }} strokeWidth="1.7" strokeLinecap="round" />
      <path d="M93 29.5l5.5 4.5-5.5 4.5" fill="none" style={{ stroke: c.primary }} strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
      <path d="M98 56H64" fill="none" style={{ stroke: c.muted }} strokeWidth="1.7" strokeLinecap="round" />
      <path d="M67 51.5L61.5 56l5.5 4.5" fill="none" style={{ stroke: c.muted }} strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="80" cy="72" r="2" style={{ fill: c.primary }} />
      <circle cx="88" cy="72" r="2" style={{ fill: c.primary }} opacity="0.5" />
      <circle cx="96" cy="72" r="2" style={{ fill: c.primary }} opacity="0.25" />
    </Frame>
  );
}

function RcloneArt() {
  return (
    <Frame>
      <rect x="14" y="16" width="52" height="56" rx="8" style={{ fill: c.card, stroke: c.border }} />
      <rect x="21" y="24" width="24" height="4" rx="2" style={{ fill: c.primary }} opacity="0.85" />
      <rect x="21" y="34" width="36" height="3" rx="1.5" style={{ fill: c.muted }} />
      <rect x="21" y="42" width="30" height="3" rx="1.5" style={{ fill: c.mutedSoft }} />
      <rect x="21" y="50" width="34" height="3" rx="1.5" style={{ fill: c.muted }} />
      <rect x="21" y="58" width="26" height="3" rx="1.5" style={{ fill: c.mutedSoft }} />
      <path d="M70 44h16" fill="none" style={{ stroke: c.primary }} strokeWidth="1.7" strokeLinecap="round" />
      <path d="M82 39.5l5 4.5-5 4.5" fill="none" style={{ stroke: c.primary }} strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
      {[
        { label: "S3", y: 15, active: true },
        { label: "SFTP", y: 37, active: false },
        { label: "SMB", y: 59, active: false },
      ].map((item) => (
        <g key={item.label}>
          <rect
            x="94"
            y={item.y}
            width="52"
            height="14"
            rx="5"
            style={{
              fill: item.active ? c.primarySoft : c.card,
              stroke: item.active ? c.primaryMid : c.border,
            }}
          />
          <circle cx="103" cy={item.y + 7} r="2.6" style={{ fill: item.active ? c.primary : c.muted }} />
          <text
            x="111"
            y={item.y + 9.5}
            fontSize="6.5"
            fontWeight="600"
            fontFamily="ui-monospace, monospace"
            style={{ fill: item.active ? c.primary : c.muted }}
          >
            {item.label}
          </text>
        </g>
      ))}
    </Frame>
  );
}

function TransferArt() {
  return (
    <Frame>
      <path d="M23 62V22" fill="none" style={{ stroke: c.primary }} strokeWidth="1.7" strokeLinecap="round" />
      <path d="M18.5 27L23 20l4.5 7" fill="none" style={{ stroke: c.primary }} strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
      <path d="M34 22v40" fill="none" style={{ stroke: c.muted }} strokeWidth="1.7" strokeLinecap="round" />
      <path d="M29.5 57L34 64l4.5-7" fill="none" style={{ stroke: c.muted }} strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
      <rect x="46" y="23" width="96" height="7" rx="3.5" style={{ fill: c.mutedSoft }} />
      <rect x="46" y="23" width="62" height="7" rx="3.5" style={{ fill: c.primary }} />
      <rect x="46" y="38" width="64" height="16" rx="8" style={{ fill: c.primarySoft, stroke: c.primaryMid }} />
      <circle cx="55" cy="46" r="4" style={{ fill: c.primary }} />
      <path d="M53 46l1.4 1.4 2.5-2.8" fill="none" stroke="white" strokeWidth="1.2" strokeLinecap="round" strokeLinejoin="round" />
      <rect x="64" y="43.5" width="34" height="3" rx="1.5" style={{ fill: c.primary }} opacity="0.8" />
      <rect x="118" y="36" width="24" height="20" rx="6" style={{ fill: c.card, stroke: c.border }} />
      <rect x="126" y="43" width="8" height="8" rx="2" style={{ fill: c.primary }} />
      <path d="M128 43v-2a2 2 0 0 1 4 0v2" fill="none" style={{ stroke: c.primary }} strokeWidth="1.3" />
      <rect x="46" y="62" width="72" height="4" rx="2" style={{ fill: c.mutedSoft }} />
      <rect x="46" y="70" width="48" height="4" rx="2" style={{ fill: c.mutedSoft }} />
    </Frame>
  );
}

function CredentialsArt() {
  return (
    <Frame>
      <circle cx="44" cy="38" r="14" style={{ fill: c.primarySoft, stroke: c.primary }} strokeWidth="1.8" />
      <circle cx="44" cy="38" r="4.5" style={{ fill: c.card, stroke: c.primary }} strokeWidth="1.6" />
      <rect x="57" y="35" width="46" height="6" rx="3" style={{ fill: c.primary }} />
      <rect x="76" y="41" width="5" height="9" rx="1.5" style={{ fill: c.primary }} />
      <rect x="88" y="41" width="5" height="12" rx="1.5" style={{ fill: c.primary }} />
      <circle cx="120" cy="26" r="8" fill="none" style={{ stroke: c.muted }} strokeWidth="1.6" />
      <path d="M112 32l-8 8" fill="none" style={{ stroke: c.muted }} strokeWidth="1.6" strokeLinecap="round" />
      <rect x="118" y="44" width="26" height="22" rx="6" style={{ fill: c.card, stroke: c.border }} />
      <rect x="126" y="53" width="10" height="8" rx="2.5" style={{ fill: c.primary }} />
      <path d="M128.5 53v-2.2a2.5 2.5 0 0 1 5 0V53" fill="none" style={{ stroke: c.primary }} strokeWidth="1.4" />
      <circle cx="131" cy="57" r="1.3" fill="white" />
    </Frame>
  );
}

function TagsArt() {
  return (
    <Frame>
      <rect x="14" y="15" width="64" height="58" rx="8" style={{ fill: c.card, stroke: c.border }} />
      <path d="M60 15l18 18H64a4 4 0 0 1-4-4z" style={{ fill: c.mutedSoft }} />
      <rect x="22" y="28" width="30" height="3.5" rx="1.75" style={{ fill: c.muted }} />
      <rect x="22" y="38" width="44" height="3" rx="1.5" style={{ fill: c.mutedSoft }} />
      <rect x="22" y="46" width="38" height="3" rx="1.5" style={{ fill: c.mutedSoft }} />
      <rect x="22" y="54" width="42" height="3" rx="1.5" style={{ fill: c.mutedSoft }} />
      {[
        { color: "#3b82f6", y: 18 },
        { color: "#a855f7", y: 37 },
        { color: "#10b981", y: 56 },
      ].map((tag) => (
        <g key={tag.color}>
          <path d={`M86 ${tag.y + 6.5}h16`} fill="none" style={{ stroke: c.border }} strokeWidth="1.4" strokeDasharray="2 2" />
          <rect x="96" y={tag.y} width="48" height="13" rx="6.5" style={{ fill: c.card, stroke: c.border }} />
          <circle cx="104" cy={tag.y + 6.5} r="3" fill={tag.color} />
          <rect x="111" y={tag.y + 5} width="24" height="3" rx="1.5" style={{ fill: c.muted }} />
        </g>
      ))}
    </Frame>
  );
}

function SemanticArt() {
  return (
    <Frame>
      <rect x="14" y="11" width="132" height="21" rx="8" style={{ fill: c.card, stroke: c.border }} />
      <circle cx="26" cy="21.5" r="3.8" fill="none" style={{ stroke: c.primary }} strokeWidth="1.6" />
      <path d="M29 24.5l3 3" style={{ stroke: c.primary }} strokeWidth="1.6" strokeLinecap="round" />
      <rect x="38" y="20" width="44" height="3" rx="1.5" style={{ fill: c.muted }} />
      <path d="M130 14l1.2 3.2 3.2 1.2-3.2 1.2-1.2 3.2-1.2-3.2-3.2-1.2 3.2-1.2z" style={{ fill: c.primary }} />
      <path d="M86 50l16-12 20 8 16-18" fill="none" style={{ stroke: c.primary }} strokeWidth="1.2" strokeDasharray="2 3" opacity="0.5" />
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <circle cx={86 + i * 18} cy={i === 1 ? 38 : i === 0 ? 50 : 46} r="2.6" style={{ fill: c.primary }} opacity={0.85 - i * 0.15} />
          <rect x="14" y={41 + i * 13} width={64 - i * 10} height="9" rx="4" style={{ fill: i === 0 ? c.primarySoft : c.card, stroke: i === 0 ? c.primaryMid : c.border }} />
          <rect x="20" y={44 + i * 13} width={40 - i * 6} height="3" rx="1.5" style={{ fill: i === 0 ? c.primary : c.muted }} opacity="0.75" />
        </g>
      ))}
    </Frame>
  );
}

export function CapabilityArt({ id }: { id: string }) {
  switch (id) {
    case "quickjump":
      return <QuickJumpArt />;
    case "history":
      return <HistoryArt />;
    case "devmode":
      return <DevModeArt />;
    case "staging":
      return <StagingArt />;
    case "workspaces":
      return <WorkspacesArt />;
    case "command-panel":
      return <CommandPanelArt />;
    case "sync":
      return <SyncArt />;
    case "rclone":
      return <RcloneArt />;
    case "transfer":
      return <TransferArt />;
    case "credentials":
      return <CredentialsArt />;
    case "tags":
      return <TagsArt />;
    case "semantic":
      return <SemanticArt />;
    default:
      return <QuickJumpArt />;
  }
}
