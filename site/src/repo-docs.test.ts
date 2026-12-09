import { existsSync, readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const repoRoot = fileURLToPath(new URL("../../", import.meta.url));

function markdownFiles(): string[] {
  const root = [
    "README.md",
    "README.zh-CN.md",
    "SECURITY.md",
    "SECURITY.zh-CN.md",
    "PROTOCOL.md",
    "PROTOCOL.zh-CN.md",
    "CONTRIBUTING.md",
    "CONTRIBUTING.zh-CN.md",
    "CODE_OF_CONDUCT.md",
    "CODE_OF_CONDUCT.zh-CN.md",
    "CHANGELOG.md",
    "CHANGELOG.zh-CN.md",
    "relay/README.md",
  ];
  const docs = readdirSync(join(repoRoot, "docs"))
    .filter((name) => name.endsWith(".md"))
    .map((name) => `docs/${name}`);
  const englishDocs = readdirSync(join(repoRoot, "docs/en"))
    .filter((name) => name.endsWith(".md"))
    .map((name) => `docs/en/${name}`);
  return [...root, ...docs, ...englishDocs];
}

function relativeMarkdownLinks(path: string): string[] {
  const text = readFileSync(join(repoRoot, path), "utf8");
  return [...text.matchAll(/!?\[[^\]]*\]\(([^)]+)\)/g)]
    .map((match) => match[1].trim().replace(/^<|>$/g, ""))
    .filter(
      (target) =>
        target.length > 0 &&
        !target.startsWith("#") &&
        !/^[a-z][a-z0-9+.-]*:/i.test(target),
    );
}

describe("documentation", () => {
  it("resolves every relative Markdown link", () => {
    const missing: string[] = [];
    for (const path of markdownFiles()) {
      for (const target of relativeMarkdownLinks(path)) {
        const clean = decodeURIComponent(target.split("#")[0].split("?")[0]);
        if (!clean) {
          continue;
        }
        const resolved = resolve(dirname(join(repoRoot, path)), clean);
        if (!existsSync(resolved)) {
          missing.push(`${path} -> ${relative(repoRoot, resolved)}`);
        }
      }
    }
    expect(missing).toEqual([]);
  });

  it("keeps English documentation free of Chinese text", () => {
    const english = [
      "SECURITY.md",
      "PROTOCOL.md",
      "CONTRIBUTING.md",
      "CODE_OF_CONDUCT.md",
      "CHANGELOG.md",
      ...readdirSync(join(repoRoot, "docs/en"))
        .filter((name) => name.endsWith(".md"))
        .map((name) => `docs/en/${name}`),
    ];
    for (const path of english) {
      expect(readFileSync(join(repoRoot, path), "utf8"), path).not.toMatch(
        /[\p{Script=Han}]/u,
      );
    }
  });

  it("ships matching English and Chinese guides", () => {
    const chinese = new Set(
      readdirSync(join(repoRoot, "docs"))
        .filter((name) => name.endsWith(".md")),
    );
    const english = new Set(
      readdirSync(join(repoRoot, "docs/en"))
        .filter((name) => name.endsWith(".md")),
    );
    expect([...english].sort()).toEqual([...chinese].sort());
  });
});
