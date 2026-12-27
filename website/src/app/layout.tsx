import type { Metadata } from "next";
import Script from "next/script";
import "./globals.css";
import { SiteProvider } from "@/components/site/site-provider";
import { assetPath } from "@/lib/utils";

export const metadata: Metadata = {
  metadataBase: new URL("https://mysonar.app"),
  title: "Sonar | 所有文件，一个窗口",
  description:
    "Sonar 把本机、远程主机、云存储、AI 助手和系统磁盘装进同一个轻量原生窗口；AI 通过 Sonar MCP 访问所有存储与设备，权限由 Sonar 管控。",
  icons: {
    icon: [{ url: assetPath("/favicon.svg"), type: "image/svg+xml" }],
  },
  openGraph: {
    type: "website",
    title: "Sonar — Every file, one window.",
    description:
      "One fast, lightweight native window for local drives, remote hosts, cloud storage, AI assistants and native disks.",
  },
};

const themeInitScript = `(() => {
  try {
    const saved = localStorage.getItem('sonar-site-theme');
    const theme = saved === 'light' || saved === 'dark' ? saved : 'light';
    document.documentElement.dataset.theme = theme;
    document.documentElement.classList.toggle('dark', theme === 'dark');
    document.documentElement.classList.toggle('light', theme === 'light');
    document.documentElement.style.colorScheme = theme;
  } catch {
    document.documentElement.dataset.theme = 'light';
    document.documentElement.classList.add('light');
  }
})();`;

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN" className="light" suppressHydrationWarning>
      <body className="min-h-screen overflow-x-clip bg-background font-default text-foreground antialiased">
        <Script id="sonar-theme-init" strategy="beforeInteractive">
          {themeInitScript}
        </Script>
        <SiteProvider>{children}</SiteProvider>
      </body>
    </html>
  );
}
