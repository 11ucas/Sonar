import { HomePage } from "@/components/home/home-page";
import { FALLBACK_RELEASES } from "@/lib/releases";
import { pageMetadata } from "@/lib/metadata";

export const metadata = pageMetadata("zh", "home");

export default function ZhHomePage() {
  return <HomePage lang="zh" releaseSet={FALLBACK_RELEASES} />;
}
