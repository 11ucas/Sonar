import type { Metadata } from "next";
import Script from "next/script";
import "./globals.css";
import { SiteProvider } from "@/components/site/site-provider";
import { assetPath } from "@/lib/utils";

export const metadata: Metadata = {
  metadataBase: new URL("https://mysonar.app"),
  title: "Sonar 1.0 | 所有文件，一个窗口",
  description:
    "Sonar 1.0 把本机、远程主机、云存储、AI 助手和系统磁盘装进同一个原生窗口，支持 100% 原生预览编辑、MCP 网关与系统原生挂载。",
  icons: {
    icon: [{ url: assetPath("/favicon.svg"), type: "image/svg+xml" }],
  },
  openGraph: {
    type: "website",
    title: "Sonar 1.0 — Every file, one window.",
    description:
      "One native window for local drives, remote hosts, cloud storage, AI clients and OS-mounted disks, with all-native previews and no bundled Chromium.",
  },
};

const themeInitScript = `(() => {
  try {
    const saved = localStorage.getItem('sonar-site-theme');
    const theme = saved === 'light' ? 'light' : 'dark';
    document.documentElement.dataset.theme = theme;
    document.documentElement.classList.toggle('dark', theme === 'dark');
    document.documentElement.classList.toggle('light', theme === 'light');
    document.documentElement.style.colorScheme = theme;
  } catch {
    document.documentElement.dataset.theme = 'dark';
    document.documentElement.classList.add('dark');
  }
})();`;

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN" className="dark" data-theme="dark" suppressHydrationWarning>
      <body className="min-h-screen overflow-x-clip bg-background font-default text-foreground antialiased">
        <Script id="sonar-theme-init" strategy="beforeInteractive">
          {themeInitScript}
        </Script>
        <SiteProvider>{children}</SiteProvider>
      </body>
    </html>
  );
}
