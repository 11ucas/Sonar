import type { Metadata } from "next";
import Script from "next/script";
import "./globals.css";
import { SiteProvider } from "@/components/site/site-provider";
import { assetPath } from "@/lib/utils";

export const metadata: Metadata = {
  metadataBase: new URL("https://mysonar.app"),
  title: "Sonar 1.0 | 所有设备，一个原生文件窗口",
  description:
    "Sonar 1.0 把本机、远程主机、云存储、手机共享端、系统原生挂载与 AI 安全文件网关收进同一个 Go + MyGo 原生 GPU 窗口。",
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
    const theme = saved === 'light' ? 'light' : 'dark';
    document.documentElement.dataset.theme = theme;
    document.documentElement.classList.toggle('dark', theme === 'dark');
    document.documentElement.classList.toggle('light', theme === 'light');
    document.documentElement.style.colorScheme = theme;
  } catch {
    document.documentElement.dataset.theme = 'dark';
    document.documentElement.classList.add('dark');
    document.documentElement.style.colorScheme = 'dark';
  }
})();`;

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html
      lang="zh-CN"
      className="dark"
      data-theme="dark"
      style={{ colorScheme: "dark" }}
      suppressHydrationWarning
    >
      <body className="min-h-screen overflow-x-clip bg-background font-default text-foreground antialiased">
        <Script id="sonar-theme-init" strategy="beforeInteractive">
          {themeInitScript}
        </Script>
        <SiteProvider>{children}</SiteProvider>
      </body>
    </html>
  );
}
