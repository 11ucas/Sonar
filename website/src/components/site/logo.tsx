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
        <linearGradient id={`${idPrefix}-fur`} x1="0.18" y1="0" x2="0.82" y2="1">
          <stop offset="0%" stopColor="#FFB64D" />
          <stop offset="52%" stopColor="#FF6826" />
          <stop offset="100%" stopColor="#DF3B16" />
        </linearGradient>
        <linearGradient id={`${idPrefix}-cheek`} x1="0.5" y1="0" x2="0.5" y2="1">
          <stop offset="0%" stopColor="#FFEFE0" />
          <stop offset="100%" stopColor="#FAD5B6" />
        </linearGradient>
      </defs>
      <g transform="translate(54 56) scale(0.305) translate(-256 -244.5)">
        <path
          d="M 140 120 C 138 100 156 90 172 103 L 222 146 C 244 140 268 140 290 146 L 340 103 C 356 90 374 100 372 120 C 370 158 371 186 382 212 C 394 238 408 256 408 272 C 408 288 396 300 380 312 L 284 384 C 268 396 244 396 228 384 L 132 312 C 116 300 104 288 104 272 C 104 256 118 238 130 212 C 141 186 142 158 140 120 Z"
          fill={`url(#${idPrefix}-fur)`}
        />
        <path d="M 164 182 L 158 128 C 157 122 164 118 169 122 L 208 156 Z" fill="#FFEBD8" />
        <path d="M 348 182 L 354 128 C 355 122 348 118 343 122 L 304 156 Z" fill="#FFEBD8" />
        <path
          d="M 104 272 C 136 256 188 264 232 296 C 243 304 250 309 256 309 C 262 309 269 304 280 296 C 324 264 376 256 408 272 C 408 288 396 300 380 312 L 284 384 C 268 396 244 396 228 384 L 132 312 C 116 300 104 288 104 272 Z"
          fill={`url(#${idPrefix}-cheek)`}
        />
        <circle cx="194" cy="236" r="19" fill="#1B1829" />
        <path
          d="M 292 243 C 304 221 330 221 342 243"
          fill="none"
          stroke="#1B1829"
          strokeWidth="14"
          strokeLinecap="round"
        />
        <path
          d="M 237 308 C 237 300 245 296 256 296 C 267 296 275 300 275 308 C 275 318 264 330 256 330 C 248 330 237 318 237 308 Z"
          fill="#1B1829"
        />
      </g>
      <g transform="translate(134 2)" fill="currentColor">
        <path d="M 34.4 40.6 C 32.8 35.4 27.9 32.8 21.6 32.8 C 14.9 32.8 10.6 35.9 10.6 40.5 C 10.6 44.5 13.7 46.7 21.8 48.5 L 27.0 49.7 C 37.6 52.1 43.2 57.0 43.2 65.8 C 43.2 76.2 34.4 83.2 21.6 83.2 C 9.4 83.2 1.4 77.2 0.0 67.2 L 10.4 65.5 C 11.5 71.2 15.4 74.3 21.8 74.3 C 28.6 74.3 32.7 71.2 32.7 66.3 C 32.7 62.0 29.7 59.7 21.8 57.9 L 16.6 56.7 C 6.2 54.3 0.4 49.4 0.4 40.8 C 0.4 30.8 9.0 24.2 21.6 24.2 C 32.8 24.2 40.4 29.7 42.4 38.8 Z" />
        <path
          fillRule="evenodd"
          d="M 85.4 24.2 C 102.8 24.2 115.4 36.8 115.4 53.8 C 115.4 70.8 102.8 83.4 85.4 83.4 C 68.0 83.4 55.4 70.8 55.4 53.8 C 55.4 36.8 68.0 24.2 85.4 24.2 Z M 85.4 33.8 C 74.2 33.8 66.4 42.1 66.4 53.8 C 66.4 65.5 74.2 73.8 85.4 73.8 C 96.6 73.8 104.4 65.5 104.4 53.8 C 104.4 42.1 96.6 33.8 85.4 33.8 Z"
        />
        <path d="M 130.0 25.4 L 140.4 25.4 L 168.4 64.4 L 168.4 25.4 L 178.6 25.4 L 178.6 82.2 L 168.4 82.2 L 140.2 43.0 L 140.2 82.2 L 130.0 82.2 Z" />
        <path
          fillRule="evenodd"
          d="M 213.6 25.4 L 224.6 25.4 L 247.2 82.2 L 236.0 82.2 L 231.0 69.0 L 206.6 69.0 L 201.6 82.2 L 190.6 82.2 Z M 227.6 59.8 L 218.8 36.8 L 210.0 59.8 Z"
        />
        <path
          fillRule="evenodd"
          d="M 259.6 25.4 L 283.4 25.4 C 296.6 25.4 304.8 32.5 304.8 43.7 C 304.8 52.1 299.6 58.3 290.8 60.5 L 306.6 82.2 L 294.4 82.2 L 280.2 61.8 L 270.0 61.8 L 270.0 82.2 L 259.6 82.2 Z M 270.0 34.4 L 270.0 52.8 L 282.8 52.8 C 290.0 52.8 294.2 49.3 294.2 43.6 C 294.2 37.9 290.0 34.4 282.8 34.4 Z"
        />
      </g>
    </svg>
  );
}
