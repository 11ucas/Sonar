export type Lang = "zh" | "en";

export const SITE_URL = "https://mysonar.app";
export const GITHUB_URL = "https://github.com/11ucas/Sonar";
export const RELEASES_URL = "https://github.com/11ucas/Sonar/releases";
export const ALPHA_URL = "https://mysonar.app/alpha/";
export const ISSUES_URL = "https://github.com/11ucas/Sonar/issues";
export const MCP_DOCS_URL =
  "https://github.com/11ucas/Sonar/blob/main/docs/configuration.md#ai-网关mcp";
export const MOUNT_DOCS_URL = "https://github.com/11ucas/Sonar/blob/main/docs/mount.md";
export const PRIVACY_URL = "https://github.com/11ucas/Sonar/blob/main/docs/privacy.md";
export const CODE_SIGNING_URL =
  "https://github.com/11ucas/Sonar/blob/main/CODE_SIGNING_POLICY.md";
export const LICENSE_URL = "https://github.com/11ucas/Sonar/blob/main/LICENSE";

export interface SiteRoutes {
  home: string;
  mcp: string;
  alternateHome: string;
  alternateMcp: string;
}

export function routes(lang: Lang): SiteRoutes {
  if (lang === "zh") {
    return { home: "/", mcp: "/mcp/", alternateHome: "/en/", alternateMcp: "/en/mcp/" };
  }
  return { home: "/en/", mcp: "/en/mcp/", alternateHome: "/", alternateMcp: "/mcp/" };
}

export function readmeUrl(lang: Lang): string {
  return lang === "zh"
    ? "https://github.com/11ucas/Sonar/blob/main/README.zh-CN.md"
    : "https://github.com/11ucas/Sonar/blob/main/README.md";
}

export function changelogUrl(lang: Lang): string {
  return lang === "zh"
    ? "https://github.com/11ucas/Sonar/blob/main/CHANGELOG.md"
    : "https://github.com/11ucas/Sonar/blob/main/CHANGELOG.en.md";
}
