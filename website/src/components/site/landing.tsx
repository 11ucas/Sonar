"use client";

import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { AccessSection } from "./access-section";
import { EcosystemStrip } from "./ecosystem-strip";
import { Hero } from "./hero";
import { InstallSection } from "./install-section";
import { McpSection } from "./mcp-section";
import { MountSection } from "./mount-section";
import { NativeSection } from "./native-section";
import { PreviewEditSection } from "./preview-edit-section";
import { QuickJump } from "./quick-jump";
import { WorkbenchSection } from "./workbench-section";

export function Landing() {
  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <Hero />
        <EcosystemStrip />
        <AccessSection />
        <MountSection />
        <McpSection />
        <PreviewEditSection />
        <WorkbenchSection />
        <NativeSection />
        <InstallSection />
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
