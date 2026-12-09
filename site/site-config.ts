export const siteConfig = {
  name: "TTYBeam",
  domain: "https://ttybeam.pages.dev",
  githubRepo: "https://github.com/tigerroarm/ttybeam",
  readme: "https://github.com/tigerroarm/ttybeam/blob/main/README.md",
  docs: {
    quickstart: "/docs/en/quickstart/",
    security: "/docs/en/security/",
    selfHosting: "/docs/en/self-hosting/",
    faq: "/docs/en/faq/",
    wave: "/docs/en/wave/",
  },
  docsZh: {
    quickstart: "/docs/quickstart/",
    security: "/docs/security/",
    selfHosting: "/docs/self-hosting/",
    faq: "/docs/faq/",
    wave: "/docs/wave/",
  },
  commands: {
    brewInstall: "brew install tigerroarm/tap/ttybeam",
    curlInstall:
      "curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh",
    share: "ttybeam",
    zsh: "ttybeam --shell zsh",
    attach: "ttybeam attach",
    waveShare: "ttybeam wave share",
    waveJoin: "ttybeam wave join <url> --split right",
  },
} as const;
