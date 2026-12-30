import type { EthernetPort } from "../types/network";

interface R4SChassisProps {
  ports?: EthernetPort[];
  size?: number;
  leads?: boolean;
  select?: (id: string) => void;
}

function isLinked(port?: EthernetPort): boolean {
  return Boolean(port && port.status !== "down");
}

function Rj45Port({
  x,
  y,
  label,
  subLabel,
  up,
  active,
  onClick,
}: {
  x: number;
  y: number;
  label: string;
  subLabel: string;
  up: boolean;
  active?: boolean;
  onClick?: () => void;
}) {
  return (
    <g
      transform={`translate(${x}, ${y})`}
      onClick={onClick}
      style={onClick ? { cursor: "pointer" } : undefined}
    >
      {/* Silk-screen label above jack */}
      <text
        x="26"
        y="-7"
        textAnchor="middle"
        fill={up ? "#d6deea" : "#7c8594"}
        fontSize="8.5"
        fontWeight="600"
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
        letterSpacing="0.6"
      >
        {label}
      </text>
      {/* Outer brushed metallic shield */}
      <rect
        x="0"
        y="0"
        width="52"
        height="42"
        rx="3.5"
        fill="url(#r4s-shield)"
        stroke={active ? "#3b82f6" : up ? "#6e7a8c" : "#3a404c"}
        strokeWidth={active ? "1.6" : "1.1"}
      />
      {/* Inner recessed dark cavity */}
      <rect x="4.5" y="5" width="43" height="32" rx="2" fill="#0b0d11" />
      {/* RJ45 stepped keyway cutout */}
      <path d="M16 5 H36 V10 H39 V32 H13 V10 H16 Z" fill="#11141b" />
      {/* 8 gold contact pins */}
      {[0, 1, 2, 3, 4, 5, 6, 7].map((i) => (
        <rect
          key={i}
          x={14.5 + i * 3.15}
          y="8.5"
          width="1.4"
          height="7.5"
          rx="0.5"
          fill={up ? "#e3b959" : "#7b6636"}
          opacity={up ? 0.95 : 0.65}
        />
      ))}
      {/* Link / Activity LEDs at bottom corners */}
      <rect
        x="6.5"
        y="31.5"
        width="6.5"
        height="3.2"
        rx="1"
        fill={up ? "#22c55e" : "#1f242d"}
      />
      <rect
        x="39"
        y="31.5"
        width="6.5"
        height="3.2"
        rx="1"
        fill={up ? "#f59e0b" : "#1f242d"}
      />
      {up && (
        <>
          <rect
            x="5.5"
            y="30.5"
            width="8.5"
            height="5.2"
            rx="2"
            fill="#22c55e"
            opacity="0.35"
            filter="url(#r4s-glow)"
          />
          <rect
            x="38"
            y="30.5"
            width="8.5"
            height="5.2"
            rx="2"
            fill="#f59e0b"
            opacity="0.3"
            filter="url(#r4s-glow)"
          />
        </>
      )}
      {/* Role caption below jack */}
      <text
        x="26"
        y="53"
        textAnchor="middle"
        fill="#6b7485"
        fontSize="7.2"
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
      >
        {subLabel}
      </text>
    </g>
  );
}

/**
 * Compact CNC anodized aluminum enclosure illustration for FriendlyElec NanoPi R4S
 * (USB-C power + dual Gigabit RJ45 ETH0/ETH1 + status LEDs).
 */
export function R4SChassis({ ports = [], size, leads = false, select }: R4SChassisProps) {
  const eth0 = ports.find((p) => p.id.toLowerCase() === "eth0") ?? ports[0];
  const eth1 = ports.find((p) => p.id.toLowerCase() === "eth1") ?? ports[1];
  const eth0Up = isLinked(eth0);
  const eth1Up = isLinked(eth1);
  const online = ports.length > 0;

  const isTiny = typeof size === "number" && size <= 44;
  const viewBox = leads ? "0 0 320 205" : "0 0 320 172";
  const widthStyle = typeof size === "number" ? { width: size, height: "auto" } : undefined;

  return (
    <svg
      viewBox={viewBox}
      className={typeof size === "number" ? "block select-none" : "block h-full max-h-[225px] w-full max-w-[330px] select-none"}
      style={widthStyle}
      role="img"
      aria-label="NanoPi R4S"
    >
      <defs>
        <linearGradient id="r4s-top" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#2c313b" />
          <stop offset="45%" stopColor="#1c2028" />
          <stop offset="100%" stopColor="#13161c" />
        </linearGradient>
        <linearGradient id="r4s-body" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#252932" />
          <stop offset="100%" stopColor="#12141a" />
        </linearGradient>
        <linearGradient id="r4s-face" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#181b22" />
          <stop offset="100%" stopColor="#0f1116" />
        </linearGradient>
        <linearGradient id="r4s-shield" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#565e6d" />
          <stop offset="50%" stopColor="#2d323c" />
          <stop offset="100%" stopColor="#1e222a" />
        </linearGradient>
        <linearGradient id="r4s-cable-lan" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#8fa8c8" />
          <stop offset="55%" stopColor="#4c6484" />
          <stop offset="100%" stopColor="#181e28" stopOpacity="0" />
        </linearGradient>
        <linearGradient id="r4s-cable-pwr" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#3c414d" />
          <stop offset="65%" stopColor="#23262e" />
          <stop offset="100%" stopColor="#121418" stopOpacity="0" />
        </linearGradient>
        <radialGradient id="r4s-shadow" cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor="#000000" stopOpacity="0.62" />
          <stop offset="70%" stopColor="#000000" stopOpacity="0.22" />
          <stop offset="100%" stopColor="#000000" stopOpacity="0" />
        </radialGradient>
        <filter id="r4s-glow" x="-40%" y="-40%" width="180%" height="180%">
          <feGaussianBlur stdDeviation="2.2" />
        </filter>
      </defs>

      {/* Soft ground shadow */}
      <ellipse cx="160" cy="158" rx="130" ry="16" fill="url(#r4s-shadow)" />

      {/* CNC aluminum top perspective shell (classic NanoPi R4S rounded rectangular case) */}
      <path
        d="M58 24 Q62 18 72 18 H248 Q258 18 262 24 L292 68 Q295 72 295 78 V84 H25 V78 Q25 72 28 68 Z"
        fill="url(#r4s-top)"
        stroke="#363c48"
        strokeWidth="1.2"
      />

      {/* CNC milled top heatsink grooves */}
      {!isTiny &&
        [0, 1, 2, 3, 4, 5].map((i) => {
          const y = 27 + i * 6.8;
          const inset = (5 - i) * 3.8;
          return (
            <line
              key={i}
              x1={66 + inset}
              y1={y}
              x2={254 - inset}
              y2={y}
              stroke="#0c0e12"
              strokeWidth="2.2"
              strokeLinecap="round"
              opacity="0.72"
            />
          );
        })}

      {/* Subtle silk-screen top branding */}
      {!isTiny && (
        <text
          x="160"
          y="53"
          textAnchor="middle"
          fill="#8c96a8"
          fontSize="10"
          fontWeight="600"
          fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
          letterSpacing="1.6"
          opacity="0.82"
        >
          NanoPi R4S
        </text>
      )}

      {/* Rear aluminum chassis body */}
      <rect
        x="24"
        y="74"
        width="272"
        height="82"
        rx="12"
        fill="url(#r4s-body)"
        stroke="#3c4351"
        strokeWidth="1.3"
      />

      {/* Recessed matte black rear I/O faceplate */}
      <rect
        x="34"
        y="82"
        width="252"
        height="66"
        rx="6"
        fill="url(#r4s-face)"
        stroke="#272c36"
        strokeWidth="1"
      />

      {/* Four corner hex screws */}
      {[
        [43, 91],
        [277, 91],
        [43, 139],
        [277, 139],
      ].map(([cx, cy], idx) => (
        <g key={idx}>
          <circle cx={cx} cy={cy} r="3.4" fill="#2a2f3a" stroke="#454d5c" strokeWidth="0.7" />
          <circle cx={cx} cy={cy} r="1.4" fill="#111318" />
        </g>
      ))}

      {/* USB-C 5V Power Jack */}
      <g transform="translate(56, 108)">
        <text
          x="15"
          y="-10"
          textAnchor="middle"
          fill="#7c8594"
          fontSize="7.8"
          fontWeight="600"
          fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
        >
          USB-C
        </text>
        <rect
          x="0"
          y="0"
          width="30"
          height="13"
          rx="6.5"
          fill="#0a0c10"
          stroke="#596272"
          strokeWidth="1.2"
        />
        <rect x="6" y="5" width="18" height="3" rx="1.2" fill="#3a4150" />
        <text
          x="15"
          y="27"
          textAnchor="middle"
          fill="#6b7485"
          fontSize="7"
          fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
        >
          5V
        </text>
      </g>

      {/* Dual Gigabit RJ45 Ports (ETH0 & ETH1) */}
      <Rj45Port
        x={106}
        y={94}
        label="ETH0"
        subLabel={eth0Up ? (eth0?.speedMbps ? `${eth0.speedMbps}M` : "UP") : "WAN"}
        up={eth0Up}
        onClick={select && eth0 ? () => select(eth0.id) : undefined}
      />
      <Rj45Port
        x={172}
        y={94}
        label="ETH1"
        subLabel={eth1Up ? (eth1?.speedMbps ? `${eth1.speedMbps}M` : "UP") : "LAN"}
        up={eth1Up}
        onClick={select && eth1 ? () => select(eth1.id) : undefined}
      />

      {/* Right side: microSD slot + SYS / LAN / WAN LED indicators */}
      <g transform="translate(238, 95)">
        <text
          x="14"
          y="-2"
          textAnchor="middle"
          fill="#7c8594"
          fontSize="7"
          fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
        >
          LED
        </text>
        {[
          { label: "SYS", on: online, color: "#ef4444" },
          { label: "LAN", on: eth1Up, color: "#22c55e" },
          { label: "WAN", on: eth0Up, color: "#3b82f6" },
        ].map((led, i) => (
          <g key={led.label} transform={`translate(0, ${8 + i * 11.5})`}>
            <circle cx="4" cy="0" r="2.3" fill={led.on ? led.color : "#232833"} />
            {led.on && (
              <circle
                cx="4"
                cy="0"
                r="4.2"
                fill={led.color}
                opacity="0.35"
                filter="url(#r4s-glow)"
              />
            )}
            <text
              x="11"
              y="2.5"
              fill="#7c8594"
              fontSize="6.8"
              fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
            >
              {led.label}
            </text>
          </g>
        ))}
      </g>

      {/* Realistic plugged-in power & Ethernet cables (overview mode) */}
      {leads && online && (
        <>
          {/* USB-C power plug & cable */}
          <rect x="64" y="109" width="14" height="16" rx="3" fill="#2b303a" stroke="#485060" strokeWidth="0.9" />
          <path
            d="M71 125 C71 154, 60 175, 52 203"
            fill="none"
            stroke="url(#r4s-cable-pwr)"
            strokeWidth="4.2"
            strokeLinecap="round"
          />

          {/* ETH0 cable if plugged */}
          {eth0Up && (
            <>
              <rect x="123" y="114" width="18" height="22" rx="2.5" fill="#9fb2c8" stroke="#d1deee" strokeWidth="0.8" />
              <path
                d="M132 136 C132 162, 126 180, 121 203"
                fill="none"
                stroke="url(#r4s-cable-lan)"
                strokeWidth="4.6"
                strokeLinecap="round"
              />
            </>
          )}

          {/* ETH1 cable if plugged */}
          {eth1Up && (
            <>
              <rect x="189" y="114" width="18" height="22" rx="2.5" fill="#9fb2c8" stroke="#d1deee" strokeWidth="0.8" />
              <path
                d="M198 136 C198 162, 203 180, 208 203"
                fill="none"
                stroke="url(#r4s-cable-lan)"
                strokeWidth="4.6"
                strokeLinecap="round"
              />
            </>
          )}
        </>
      )}
    </svg>
  );
}
