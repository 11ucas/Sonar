"use client";

import { FeatureBento } from "./feature-bento";
import { Hero } from "./hero";
import { InstallSection } from "./install-section";
import { Lightbox } from "./lightbox";
import { OpenSourceSection } from "./open-source-section";
import { ProcessSection } from "./process-section";
import { QuickJump } from "./quick-jump";
import { TrustStrip } from "./trust-strip";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";

export function Landing() {
  return (
    <div className="relative min-h-screen w-full overflow-x-clip">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 -z-10 h-full w-full bg-[linear-gradient(to_right,#e5e7eb_1px,transparent_1px),linear-gradient(to_bottom,#e5e7eb_1px,transparent_1px)] bg-[size:3rem_3rem] [mask-image:radial-gradient(ellipse_60%_50%_at_50%_0%,#000_70%,transparent_110%)] dark:bg-[linear-gradient(to_right,#ffffff0d_1px,transparent_1px),linear-gradient(to_bottom,#ffffff0d_1px,transparent_1px)]"
      />
      <Navbar />
      <main id="top" className="relative z-0 mx-auto mt-8 w-full md:mt-12 lg:mt-16">
        <Hero />
        <TrustStrip />
        <FeatureBento />
        <ProcessSection />
        <InstallSection />
        <OpenSourceSection />
      </main>
      <Footer />
      <QuickJump />
      <Lightbox />
    </div>
  );
}
