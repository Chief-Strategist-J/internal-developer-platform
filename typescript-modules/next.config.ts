import type { NextConfig } from "next";

const backendTarget = process.env["BACKEND_URL"] || process.env["NEXT_PUBLIC_BACKEND_URL"] || "http://platform-api:8080";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  output: "standalone",
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${backendTarget}/api/:path*`,
      },
    ];
  },
};

export default nextConfig;
