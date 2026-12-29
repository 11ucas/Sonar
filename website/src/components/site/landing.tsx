"use client";

import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { ConnectSection } from "./connect-section";
import { DeviceHubSection } from "./device-hub-section";
import { Hero } from "./hero";
import { InstallSection } from "./install-section";
import { McpSection } from "./mcp-section";
import { MoreCapabilities } from "./more-capabilities";
import { NativeSection } from "./native-section";
import { PreviewEditSection } from "./preview-edit-section";
import { QuickJump } from "./quick-jump";
import { SplitSection } from "./split-section";

export function Landing() {
  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <Hero />
        <DeviceHubSection />
        <McpSection />
        <PreviewEditSection />
        <SplitSection />
        <ConnectSection />
        <NativeSection />
        <MoreCapabilities />
        <InstallSection />
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
