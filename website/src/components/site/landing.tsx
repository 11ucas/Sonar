"use client";

import { ArrowRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { assetPath } from "@/lib/utils";
import { FeatureShowcase } from "./feature-showcase";
import { Hero } from "./hero";
import { InstallSection } from "./install-section";
import { QuickJump } from "./quick-jump";
import { SocialProof } from "./social-proof";
import { useSite } from "./site-provider";

export function Landing() {
  const { t } = useSite();

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <Hero />
        <SocialProof />
        <FeatureShowcase />
        <div className="-mt-6 pb-14 text-center md:pb-20">
          <Button asChild variant="secondary" size="lg">
            <a href={assetPath("/features/")}>
              {t.allFeaturesCta}
              <ArrowRight className="ml-2 h-4 w-4" />
            </a>
          </Button>
        </div>
        <InstallSection />
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
