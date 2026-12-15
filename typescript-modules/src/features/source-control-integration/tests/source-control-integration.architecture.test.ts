import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";

function walkTsFiles(dir: string): string[] {
  if (!fs.existsSync(dir)) return [];
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  const files: string[] = [];
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) files.push(...walkTsFiles(full));
    else if (entry.name.endsWith(".ts") || entry.name.endsWith(".tsx")) files.push(full);
  }
  return files;
}

test("source-control-integration architecture: zero cross-feature imports (absolute or relative)", () => {
  const featuresRoot = path.resolve(process.cwd(), "src", "features");
  const featureDir = path.join(featuresRoot, "source-control-integration");
  const files = walkTsFiles(featureDir);
  assert.ok(files.length >= 10, "expected source-control-integration files");

  for (const filePath of files) {
    const rel = path.relative(featureDir, filePath).replaceAll(path.sep, "/");
    const source = fs.readFileSync(filePath, "utf-8");
    const importMatches = source.matchAll(/from\s+["']([^"']+)["']/g);
    for (const match of importMatches) {
      const target = match[1];
      if (!target) continue;
      if (target.includes("features/")) {
        const idx = target.indexOf("features/");
        const importedFeature = target.slice(idx + "features/".length).split("/")[0];
        assert.equal(importedFeature, "source-control-integration", `${rel} must not import feature ${importedFeature}`);
      }
      if (target.startsWith(".")) {
        const resolved = path.resolve(path.dirname(filePath), target);
        const relFromFeatures = path.relative(featuresRoot, resolved).replaceAll(path.sep, "/");
        if (!relFromFeatures.startsWith("..")) {
          const importedFeature = relFromFeatures.split("/")[0];
          assert.equal(importedFeature, "source-control-integration", `${rel} must not cross-import ${relFromFeatures}`);
        }
      }
    }
  }
});

test("source-control-integration security & test hygiene: zero PasswordInput, zero globalThis.fetch mocks, zero brittle w={360}", () => {
  const featureDir = path.resolve(process.cwd(), "src", "features", "source-control-integration");
  for (const filePath of walkTsFiles(featureDir)) {
    const rel = path.relative(featureDir, filePath).replaceAll(path.sep, "/");
    if (rel === "tests/source-control-integration.architecture.test.ts") continue;
    const source = fs.readFileSync(filePath, "utf-8");
    assert.ok(!/PasswordInput/.test(source), `${rel} must never use PasswordInput`);
    assert.ok(!/globalThis\.fetch\s*=/.test(source), `${rel} must never override globalThis.fetch`);
    if (rel.startsWith("ui/")) {
      assert.ok(!/\bw=\{360\}/.test(source), `${rel} must not hardcode brittle w={360} input widths`);
    }
  }
});
