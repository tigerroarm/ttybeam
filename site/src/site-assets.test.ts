import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { siteConfig } from "../site-config";

function readSiteFile(path: string): Buffer {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)));
}

describe("social preview assets", () => {
  it("uses the matching language image on each landing page", () => {
    const english = readSiteFile("../index.html").toString("utf8");
    const chinese = readSiteFile("../zh/index.html").toString("utf8");

    expect(english).toContain('property="og:image" content="{{SITE_URL}}/brand/og.png"');
    expect(english).toContain('name="twitter:image" content="{{SITE_URL}}/brand/og.png"');
    expect(chinese).toContain('property="og:image" content="{{SITE_URL}}/brand/og-zh.png"');
    expect(chinese).toContain('name="twitter:image" content="{{SITE_URL}}/brand/og-zh.png"');
  });

  it("uses the Chinese social preview in the Chinese README", () => {
    const chineseReadme = readSiteFile("../../README.zh-CN.md").toString("utf8");
    expect(chineseReadme).toContain("site/public/brand/og-zh.png");
    expect(chineseReadme).not.toContain("site/public/brand/og.png");
  });

  it("ships 1200 by 630 PNG previews", () => {
    for (const name of ["og.png", "og-zh.png"]) {
      const image = readSiteFile(`../public/brand/${name}`);
      expect(image.subarray(0, 8).toString("hex")).toBe("89504e470d0a1a0a");
      expect(image.readUInt32BE(16)).toBe(1200);
      expect(image.readUInt32BE(20)).toBe(630);
    }
  });
});

describe("documentation language links", () => {
  it("keeps English and Chinese documentation paths separate", () => {
    for (const path of Object.values(siteConfig.docs)) {
      expect(path).toContain("/docs/en/");
    }
    for (const path of Object.values(siteConfig.docsZh)) {
      expect(path).toContain("/docs/");
      expect(path).not.toContain("/docs/en/");
    }
  });

  it("uses Chinese documentation tokens on the Chinese landing page", () => {
    const chinese = readSiteFile("../zh/index.html").toString("utf8");
    expect(chinese).toContain("{{DOCS_ZH_QUICKSTART}}");
    expect(chinese).toContain("{{DOCS_ZH_SECURITY}}");
    expect(chinese).toContain("{{DOCS_ZH_WAVE}}");
    expect(chinese).not.toContain("{{DOCS_QUICKSTART}}");
    expect(chinese).not.toContain("{{DOCS_SECURITY}}");
  });

  it("opens the matching security document from the viewer", () => {
    const viewer = readSiteFile("../t/index.html").toString("utf8");
    expect(viewer).toContain('href="/docs/en/security/"');
    expect(viewer).toContain('data-href-zh="/docs/security/"');
  });

  it("renders separate English and Chinese documentation pages", () => {
    const english = readSiteFile("../public/docs/en/security/index.html").toString(
      "utf8",
    );
    const chinese = readSiteFile("../public/docs/security/index.html").toString(
      "utf8",
    );
    expect(english).toContain("Security model");
    expect(english).not.toContain("安全说明");
    expect(chinese).toContain("安全说明");
    expect(chinese).toContain('/docs/en/security/');
  });
});
