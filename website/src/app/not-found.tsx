import { SonarLogo } from "@/components/site/logo";
import { assetPath } from "@/lib/utils";

export default function NotFound() {
  return (
    <main className="not-found">
      <a href={assetPath("/")} aria-label="Sonar" className="not-found-brand">
        <SonarLogo idPrefix="not-found" />
      </a>
      <p className="not-found-code">404</p>
      <h1>这个地址没有文件。</h1>
      <p className="not-found-en">There is no file at this address.</p>
      <div className="not-found-actions">
        <a className="button button-primary" href={assetPath("/")}>
          回到中文首页
        </a>
        <a className="button button-ghost" href={assetPath("/en/")}>
          Go to English home
        </a>
      </div>
    </main>
  );
}
