import { cn } from "@/lib/utils";

interface SonarLogoProps {
  className?: string;
  idPrefix?: string;
}

export function SonarLogo({ className, idPrefix = "sonar" }: SonarLogoProps) {
  return (
    <svg
      className={cn("brand-logo", className)}
      viewBox="0 0 460 112"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      role="img"
      aria-label="SONAR"
    >
      <defs>
        <linearGradient id={`${idPrefix}-fox-l`} x1="0.1" y1="0" x2="0.9" y2="1">
          <stop offset="0%" stopColor="#FFB454" />
          <stop offset="55%" stopColor="#F9692C" />
          <stop offset="100%" stopColor="#DC3E1B" />
        </linearGradient>
        <linearGradient id={`${idPrefix}-fox-r`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#FF8833" />
          <stop offset="100%" stopColor="#CE3516" />
        </linearGradient>
        <linearGradient id={`${idPrefix}-blue`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#38BDF8" />
          <stop offset="100%" stopColor="#1774F4" />
        </linearGradient>
        <linearGradient id={`${idPrefix}-teal`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#6EE7B7" />
          <stop offset="100%" stopColor="#10B981" />
        </linearGradient>
      </defs>
      <g transform="translate(2, 0)">
        <path d="M 10 47 L 26 23 L 44 35 L 20 67 C 14 63 8 54 10 47 Z" fill={`url(#${idPrefix}-teal)`} fillOpacity="0.94" />
        <path d="M 106 47 L 90 23 L 72 35 L 96 67 C 102 63 108 54 106 47 Z" fill={`url(#${idPrefix}-blue)`} fillOpacity="0.96" />
        <path d="M 22 14 C 21.5 10.2 26 7.8 29.2 10.2 L 50.5 26.5 C 55.2 25.5 60.8 25.5 65.5 26.5 L 86.8 10.2 C 90 7.8 94.5 10.2 94 14 L 90 48 L 103 63 C 105.8 66.2 105.2 71.2 101.6 73.6 L 62.6 100.8 C 59.8 102.7 56.2 102.7 53.4 100.8 L 14.4 73.6 C 10.8 71.2 10.2 66.2 13 63 L 26 48 Z" fill={`url(#${idPrefix}-fox-l)`} />
        <path d="M 58 25.8 C 60.6 25.8 63.2 26 65.5 26.5 L 86.8 10.2 C 90 7.8 94.5 10.2 94 14 L 90 48 L 103 63 C 105.8 66.2 105.2 71.2 101.6 73.6 L 62.6 100.8 C 61.1 101.8 59.6 102.2 58 102.2 Z" fill={`url(#${idPrefix}-fox-r)`} fillOpacity="0.50" />
        <path d="M 14.4 73.6 C 24 68.2 38 71.5 53.4 84.5 L 58 88.2 L 62.6 84.5 C 78 71.5 92 68.2 101.6 73.6 L 62.6 100.8 C 59.8 102.7 56.2 102.7 53.4 100.8 Z" fill="#FFFFFF" fillOpacity="0.22" />
        <circle cx="41.5" cy="56.5" r="5.6" fill="var(--bg-canvas)" />
        <path d="M 66.5 58 C 70 51.5 78 51.5 81.5 58" fill="none" stroke="var(--bg-canvas)" strokeWidth="5.2" strokeLinecap="round" />
        <path d="M 51.5 89.2 L 58 95.8 L 64.5 89.2 C 62 87.2 54 87.2 51.5 89.2 Z" fill="#1E1B2E" />
      </g>
      <g transform="translate(144, 2)" fill="currentColor">
        <path d="M 34.4 40.6 C 32.8 35.4 27.9 32.8 21.6 32.8 C 14.9 32.8 10.6 35.9 10.6 40.5 C 10.6 44.5 13.7 46.7 21.8 48.5 L 27.0 49.7 C 37.6 52.1 43.2 57.0 43.2 65.8 C 43.2 76.2 34.4 83.2 21.6 83.2 C 9.4 83.2 1.4 77.2 0.0 67.2 L 10.0 65.6 C 11.1 71.4 15.2 74.6 21.8 74.6 C 28.8 74.6 33.1 71.4 33.1 66.4 C 33.1 62.0 30.0 59.6 22.0 57.8 L 16.8 56.6 C 6.4 54.2 0.6 49.4 0.6 40.8 C 0.6 30.8 9.2 24.4 21.6 24.4 C 32.8 24.4 40.2 29.8 42.2 38.8 Z" transform="translate(0, 0.2)" />
        <path fillRule="evenodd" d="M 85.0 24.4 C 102.2 24.4 114.6 36.8 114.6 53.8 C 114.6 70.8 102.2 83.2 85.0 83.2 C 67.8 83.2 55.4 70.8 55.4 53.8 C 55.4 36.8 67.8 24.4 85.0 24.4 Z M 85.0 33.4 C 73.6 33.4 65.6 41.9 65.6 53.8 C 65.6 65.7 73.6 74.2 85.0 74.2 C 96.4 74.2 104.4 65.7 104.4 53.8 C 104.4 41.9 96.4 33.4 85.0 33.4 Z" />
        <path d="M 129.0 25.6 L 138.8 25.6 L 167.2 65.4 L 167.2 25.6 L 176.8 25.6 L 176.8 82.0 L 167.2 82.0 L 138.6 42.0 L 138.6 82.0 L 129.0 82.0 Z" />
        <path fillRule="evenodd" d="M 212.2 25.6 L 222.8 25.6 L 245.2 82.0 L 234.6 82.0 L 229.6 68.8 L 205.2 68.8 L 200.2 82.0 L 189.8 82.0 Z M 226.4 60.2 L 217.5 36.6 L 208.4 60.2 Z" />
        <path fillRule="evenodd" d="M 258.0 25.6 L 281.4 25.6 C 294.4 25.6 302.4 32.6 302.4 43.6 C 302.4 52.0 297.4 58.2 288.6 60.4 L 304.2 82.0 L 292.6 82.0 L 278.4 61.6 L 267.8 61.6 L 267.8 82.0 L 258.0 82.0 Z M 267.8 34.2 L 267.8 53.2 L 280.8 53.2 C 288.2 53.2 292.4 49.6 292.4 43.7 C 292.4 37.8 288.2 34.2 280.8 34.2 Z" />
      </g>
    </svg>
  );
}
