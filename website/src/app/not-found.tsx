import { assetPath } from "@/lib/utils";

export default function NotFound() {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-4 text-center text-foreground">
      <h1 className="font-heading text-6xl font-bold">404</h1>
      <p className="text-sm text-muted-foreground">
        Page not found ·{" "}
        <a href={assetPath("/")} className="underline underline-offset-4 hover:text-foreground">
          Back to Sonar
        </a>
      </p>
    </main>
  );
}
