import Link from "next/link";
import { SonarLogo } from "./logo";
import type { SiteContent } from "@/lib/content";

interface FooterProps {
  footer: SiteContent["footer"];
  homePath: string;
  onHome: boolean;
}

export function Footer({ footer, homePath, onHome }: FooterProps) {
  const year = new Date().getFullYear();

  return (
    <footer className="site-footer">
      <div className="container">
        <div className="footer-grid">
          <div className="footer-brand">
            <Link href={homePath} aria-label="Sonar">
              <SonarLogo idPrefix="footer" />
            </Link>
            <p>{footer.tagline}</p>
          </div>
          {footer.columns.map((column) => (
            <div key={column.title} className="footer-column">
              <h2>{column.title}</h2>
              <ul>
                {column.links.map((link) => {
                  const isHash = link.href.startsWith("#");
                  if (link.external) {
                    return (
                      <li key={link.label}>
                        <a href={link.href} target="_blank" rel="noopener noreferrer">
                          {link.label}
                        </a>
                      </li>
                    );
                  }
                  if (isHash) {
                    return (
                      <li key={link.label}>
                        {onHome ? (
                          <a href={link.href}>{link.label}</a>
                        ) : (
                          <Link href={`${homePath}${link.href}`}>{link.label}</Link>
                        )}
                      </li>
                    );
                  }
                  return (
                    <li key={link.label}>
                      <Link href={link.href}>{link.label}</Link>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
        <div className="footer-bottom">
          <span>© {year} Sonar</span>
          <span>{footer.license}</span>
        </div>
      </div>
    </footer>
  );
}
