import type { NextConfig } from "next";

const backendTarget = process.env["BACKEND_URL"] || process.env["NEXT_PUBLIC_BACKEND_URL"] || "http://platform-api:8080";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  output: "standalone",
  async rewrites() {
    return [
      ...["/api/:path*", "/v1/:path*", "/healthz", "/readyz"].map((source) => ({ source, destination: `${backendTarget}${source}` })),
    ];
  },
};

export default nextConfig;
