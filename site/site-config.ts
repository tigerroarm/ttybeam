export const siteConfig = {
  name: "TTYBeam",
  nameCn: "终端光束",
  domain: "https://ttybeam.pages.dev",
  githubRepo: "https://github.com/tigerroarm/ttybeam",
  readme: "https://github.com/tigerroarm/ttybeam/blob/main/README.md",
  docs: {
    quickstart: "https://github.com/tigerroarm/ttybeam/blob/main/docs/quickstart.md",
    security: "https://github.com/tigerroarm/ttybeam/blob/main/docs/security.md",
    selfHosting: "https://github.com/tigerroarm/ttybeam/blob/main/docs/self-hosting.md",
    faq: "https://github.com/tigerroarm/ttybeam/blob/main/docs/faq.md",
    wave: "https://github.com/tigerroarm/ttybeam/blob/main/docs/wave.md",
  },
  commands: {
    brewInstall: "brew install tigerroarm/tap/ttybeam",
    curlInstall:
      "curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh",
    share: "ttybeam share",
    shareWritable: "ttybeam share --writable",
  },
} as const;
