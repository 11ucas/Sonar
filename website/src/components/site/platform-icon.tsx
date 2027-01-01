import type { PlatformOS } from "@/lib/releases";

interface PlatformIconProps {
  os: PlatformOS;
  className?: string;
  width?: number;
  height?: number;
}

export function PlatformIcon({ os, className, width = 18, height = 18 }: PlatformIconProps) {
  const common = {
    width,
    height,
    viewBox: "0 0 24 24",
    className,
    "aria-hidden": true as const,
  };

  switch (os) {
    case "macos":
      return (
        <svg {...common} fill="currentColor">
          <path d="M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.56-1.702" />
        </svg>
      );
    case "windows":
      return (
        <svg {...common} fill="currentColor">
          <path d="M3 5.5 10.4 4.4v7.1H3V5.5Zm8.4-1.3L21 2.6v9h-9.6V4.2ZM3 12.5h7.4v7.1L3 18.5v-6Zm8.4 0H21v9l-9.6-1.4v-7.6Z" />
        </svg>
      );
    case "linux":
      return (
        <svg {...common} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <rect x="3" y="4" width="18" height="16" rx="2" />
          <path d="m7 10 3 2-3 2M12 15h5" />
        </svg>
      );
    case "android":
      return (
        <svg {...common} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <rect x="7" y="3" width="10" height="18" rx="2" />
          <path d="M11 18h2" />
        </svg>
      );
    case "ios":
      return (
        <svg {...common} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <rect x="6.5" y="2.5" width="11" height="19" rx="3" />
          <path d="M10.5 18.5h3" />
        </svg>
      );
    default:
      return (
        <svg {...common} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <path d="M12 3v12M7 11l5 5 5-5M4 21h16" />
        </svg>
      );
  }
}
