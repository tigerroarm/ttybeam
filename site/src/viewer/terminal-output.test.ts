import { expect, it } from "vitest";
import { TerminalOutput } from "./terminal-output";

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
