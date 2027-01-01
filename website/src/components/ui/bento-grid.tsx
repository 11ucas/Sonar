import type { ReactNode } from "react";
import { Maximize2, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

export const BentoGrid = ({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) => {
  return <div className={cn("grid w-full grid-cols-3 gap-4", className)}>{children}</div>;
};

export const BentoCard = ({
  id,
  name,
  description,
  eyebrow,
  icon: Icon,
  background,
  chips,
  className,
  onClick,
  clickLabel,
}: {
  id?: string;
  name: string;
  description: string;
  eyebrow?: string;
  icon: LucideIcon;
  background: ReactNode;
  chips?: string[];
  className?: string;
  onClick?: () => void;
  clickLabel?: string;
}) => (
  <article
    id={id}
    className={cn(
      "group relative col-span-3 flex min-h-[21rem] scroll-mt-24 flex-col justify-between overflow-hidden rounded-xl border border-border/60 bg-card",
      "shadow-[0_-20px_80px_-20px_#00000014_inset] dark:shadow-[0_-20px_80px_-20px_#ffffff1f_inset]",
      className,
    )}
  >
    <div className="absolute inset-0 transition-transform duration-500 ease-out group-hover:scale-[1.03]">
      {background}
    </div>

    <div className="pointer-events-none relative z-10 mt-auto flex w-full flex-col gap-2 p-6">
      <div className="flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.18em] text-muted-foreground">
        <Icon className="h-4 w-4 text-violet-500 dark:text-violet-300" />
        <span>{eyebrow}</span>
      </div>
      <h3 className="text-balance font-heading text-xl font-semibold text-foreground md:text-2xl">
        {name}
      </h3>
      <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">{description}</p>
      {chips && chips.length > 0 && (
        <div className="mt-1 flex flex-wrap gap-1.5">
          {chips.map((chip) => (
            <span
              key={chip}
              className="rounded-full border border-border/70 bg-background/70 px-2.5 py-0.5 font-mono text-[10px] text-muted-foreground backdrop-blur-sm"
            >
              {chip}
            </span>
          ))}
        </div>
      )}
    </div>

    {onClick && (
      <>
        <button
          type="button"
          onClick={onClick}
          aria-label={clickLabel ?? name}
          className="absolute inset-0 z-20 cursor-zoom-in focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-violet-500"
        />
        <Maximize2 className="pointer-events-none absolute right-5 top-5 z-30 h-4 w-4 text-muted-foreground opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
      </>
    )}
  </article>
);
