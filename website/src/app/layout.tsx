import type { Metadata } from "next";
import Script from "next/script";
import "./globals.css";
import { SiteProvider } from "@/components/site/site-provider";
import { assetPath } from "@/lib/utils";

export const metadata: Metadata = {
  metadataBase: new URL("https://mysonar.app"),
  title: "Sonar | 不止 Finder，你的全设备原生文件工作台",
  description:
    "基于 Go 与 MyGo 原生 GPU 渲染，轻量流畅跨 macOS、Windows、Linux 与 Android。一窗打通 SSH/SFTP 与 Sonar Connect 多端互联、多云对象存储、多 Tab 自由分屏、全格式预览编辑与毫秒级全局搜索。",
  icons: {
    icon: [{ url: assetPath("/favicon.svg"), type: "image/svg+xml" }],
  },
  openGraph: {
    type: "website",
    title: "Sonar — Beyond Finder. Your Native File Workspace Across Every Device.",
    description:
      "Native GPU-rendered file workspace for macOS, Windows, Linux and Android. Multi-device access over SSH/SFTP & Sonar Connect, multi-cloud object storage, split tabs & previews, WYSIWYG Markdown/code/image editing, and millisecond global search.",
  },
};

const themeInitScript = `(() => {
  try {
    const saved = localStorage.getItem('sonar-site-theme');
    const theme = saved === 'light' || saved === 'dark' ? saved : 'dark';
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
    <html lang="zh-CN" className="dark" suppressHydrationWarning>
      <body className="min-h-screen overflow-x-clip bg-background font-default text-foreground antialiased">
        <Script id="sonar-theme-init" strategy="beforeInteractive">
          {themeInitScript}
        </Script>
        <SiteProvider>{children}</SiteProvider>
      </body>
    </html>
  );
}
