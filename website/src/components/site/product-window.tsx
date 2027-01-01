import { CAPTURE_HEIGHT, CAPTURE_WIDTH } from "@/lib/assets";
import { cx } from "@/lib/utils";

interface ProductWindowProps {
  src: string;
  alt: string;
  caption?: string;
  className?: string;
  priority?: boolean;
}

export function ProductWindow({ src, alt, caption, className, priority = false }: ProductWindowProps) {
  return (
    <figure className={cx("product-window", className)}>
      <div className="product-window-frame">
        <img
          src={src}
          alt={alt}
          width={CAPTURE_WIDTH}
          height={CAPTURE_HEIGHT}
          loading={priority ? "eager" : "lazy"}
          decoding="async"
        />
      </div>
      {caption ? <figcaption>{caption}</figcaption> : null}
    </figure>
  );
}
