import { SiteShell } from "@/components/site/site-shell";
import { assetPath } from "@/lib/utils";

export default function NotFound() {
  return (
    <SiteShell lang="zh" currentPage={null} alternateHref="/en/">
      <section className="not-found" aria-labelledby="not-found-title">
        <div className="container">
          <div className="not-found-inner">
            <p className="not-found-code">404</p>
            <h1 id="not-found-title">这个地址没有文件。</h1>
            <p className="not-found-en" lang="en">
              There is no file at this address.
            </p>
            <p className="not-found-body">
              页面可能已被移动或删除。返回首页，或从顶部导航继续浏览。
            </p>
            <p className="not-found-body" lang="en">
              The page may have moved or been removed. Head back home or continue from the
              navigation above.
            </p>
            <div className="not-found-actions">
              <a className="button button-primary" href={assetPath("/")}>
                回到中文首页
              </a>
              <a className="button button-ghost" href={assetPath("/en/")} lang="en" hrefLang="en">
                Go to English home
              </a>
            </div>
          </div>
        </div>
      </section>
    </SiteShell>
  );
}
