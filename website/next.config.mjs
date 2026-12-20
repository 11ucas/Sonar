const rawBase = process.env.NEXT_PUBLIC_BASE_PATH ?? process.env.VITE_BASE_PATH ?? "";
const basePath = rawBase === "/" || rawBase === "" ? "" : `/${rawBase.replace(/^\/+|\/+$/g, "")}`;

/** @type {import('next').NextConfig} */
const nextConfig = {
  output: "export",
  basePath,
  images: { unoptimized: true },
  env: {
    NEXT_PUBLIC_BASE_PATH: basePath,
    NEXT_PUBLIC_STATIC_BASE: process.env.NEXT_PUBLIC_STATIC_BASE ?? "",
    NEXT_PUBLIC_STATIC_VERSION: process.env.NEXT_PUBLIC_STATIC_VERSION ?? "",
  },
  trailingSlash: true,
};

export default nextConfig;
