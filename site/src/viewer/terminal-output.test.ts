import { expect, it } from "vitest";
import { resizeTerminalAfterOutput, TerminalOutput } from "./terminal-output";

it("coalesces small frames and does not cross a flush boundary", async () => {
  let scheduled: (() => void) | undefined;
  const writes: number[][] = [];
  const callbacks: Array<() => void> = [];
  const output = new TerminalOutput((bytes, done) => {
    writes.push([...bytes]);
    callbacks.push(done);
  }, (run) => {
    scheduled = run;
    return () => { scheduled = undefined; };
  });
  output.enqueue(Uint8Array.of(1, 2));
  output.enqueue(Uint8Array.of(3, 4));
  expect(writes).toEqual([]);
  scheduled?.();
  const flushed = output.flush();
  expect(writes).toEqual([[1, 2, 3, 4]]);
  callbacks.shift()?.();
  await flushed;
  output.enqueue(Uint8Array.of(5));
  scheduled?.();
  expect(writes).toEqual([[1, 2, 3, 4], [5]]);
});

it("backs up the reader at high water and releases it when the view closes", async () => {
  const sizes: number[] = [];
  const callbacks: Array<() => void> = [];
  const output = new TerminalOutput((bytes, done) => {
    sizes.push(bytes.length);
    callbacks.push(done);
  });
  const chunk = new Uint8Array(64 * 1024);
  for (let i = 0; i < 4; i++) expect(output.enqueue(chunk)).toBeUndefined();
  const blocked = output.enqueue(chunk);
  expect(blocked).toBeInstanceOf(Promise);
  expect(sizes).toEqual([chunk.length]);
  output.dispose();
  await blocked;
  callbacks[0]();
  expect(sizes).toEqual([chunk.length]);
});

it("parses pre-resize bytes at the old geometry, without flushing unchanged metadata", async () => {
  const events: string[] = [];
  let parsed: (() => void) | undefined;
  const terminal = {
    cols: 80,
    rows: 24,
    resize(cols: number, rows: number) {
      events.push(`resize:${cols}x${rows}`);
      this.cols = cols;
      this.rows = rows;
    },
  };
  const output = new TerminalOutput((bytes, done) => {
    parsed = () => {
      events.push(`parse:${bytes[0]}+${bytes[1]} @ ${terminal.cols}x${terminal.rows}`);
      done();
    };
  }, () => () => {});
  output.enqueue(Uint8Array.of(1));
  await resizeTerminalAfterOutput(terminal, output, 80, 24, () => true);
  expect(parsed).toBeUndefined();
  output.enqueue(Uint8Array.of(2));
  const resizing = resizeTerminalAfterOutput(terminal, output, 120, 40, () => true);
  expect(events).toEqual([]);
  parsed?.();
  await resizing;
  expect(events).toEqual(["parse:1+2 @ 80x24", "resize:120x40"]);
});

it("does not resize a stale terminal after pending output drains", async () => {
  let complete: (() => void) | undefined;
  let isCurrent = true;
  const terminal = { cols: 80, rows: 24, resize: () => { throw new Error("stale resize"); } };
  const output = new TerminalOutput((_bytes, done) => { complete = done; }, () => () => {});
  output.enqueue(Uint8Array.of(1));
  const resizing = resizeTerminalAfterOutput(terminal, output, 120, 40, () => isCurrent);
  isCurrent = false;
  complete?.();
  await resizing;
});
