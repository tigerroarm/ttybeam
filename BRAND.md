# TTYBeam brand notes

## Name

- Public name: TTYBeam
- CLI: `ttybeam`
- Repository: `tigerroarm/ttybeam`
- There is no Chinese product alias. Use TTYBeam in Chinese copy as well.

## Positioning

English: Control your terminal, not your desktop.

Chinese: 换台设备，接着用这台电脑的终端。

Tagline:

- Share the terminal, not the screen.
- 分享终端，不共享桌面。

## Voice

- Describe TTYBeam as a terminal workspace you can open on another device. One link exposes
  multiple terminals as browser tabs.
- State that a normal share is writable and that `--read-only` is watch-only.
- Explain both modes. Standalone mode starts its own shells. Wave mode shares existing Wave
  terminal panels, and the browser can create real Wave terminals.
- Say that a writable browser can switch and type into every shared terminal. It can close
  terminals created by the share, not the initial standalone terminal or an existing Wave panel.
- Call out the current limits: 24 terminals and 8 browser connections per workspace.
- Describe Wave support as tested against Wave 0.14.5 through an internal local RPC. Do not
  imply a stable public plugin API, official Wave support, or compatibility with future Wave
  releases.
- Say that `ttybeam wave join` opens the same share in another Wave window and stores the full
  link, including its secret fragment, in local Wave panel configuration.
- Call out relay metadata and the limits of end-to-end encryption.
- Say that `WAVETERM_JWT` stays local to the Wave RPC bridge, but a writable Wave share can
  read and print it from the real shell.
- Do not promise availability, absolute security, or a stable connection in every region.
- Use "TTYBeam" as the product name. Do not add a Chinese translation or metaphor.

## Visual

- Near-black background, warm off-white text, soft green accent.
- Thin borders, terminal-like details, restrained spacing.
- Avoid neon gradients, floating cards, glow effects, and decorative beam imagery.
- Use the terminal itself as the main visual, not abstract marketing art.
- Keep `site/public/brand/og.png` and `site/public/brand/og-zh.png` at 1200 × 630.
  The English and Chinese landing pages use their matching language image.
