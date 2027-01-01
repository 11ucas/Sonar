import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import "./globals.css";
import { SITE_URL } from "@/lib/site";
import { assetPath } from "@/lib/utils";

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  icons: {
    icon: [{ url: assetPath("/favicon.svg"), type: "image/svg+xml" }],
  },
};

export const viewport: Viewport = {
  themeColor: "#f6f5f0",
  width: "device-width",
  initialScale: 1,
};

const bootScript = [
  "var d=document.documentElement;",
  "d.classList.remove('no-js');d.classList.add('js');",
  "try{if(/\\/en(\\/|$)/.test(location.pathname)){d.lang='en';}}catch(e){}",
  "window.setTimeout(function(){d.classList.add('reveal-fallback');},3000);",
].join("");

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="zh-CN" className="no-js" suppressHydrationWarning>
      <body>
        <script dangerouslySetInnerHTML={{ __html: bootScript }} />
        {children}
      </body>
    </html>
  );
}
