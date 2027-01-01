import { HomePage } from "@/components/home/home-page";
import { FALLBACK_RELEASES } from "@/lib/releases";
import { pageMetadata } from "@/lib/metadata";

export const metadata = pageMetadata("en", "home");

export default function EnHomePage() {
  return <HomePage lang="en" releaseSet={FALLBACK_RELEASES} />;
}
