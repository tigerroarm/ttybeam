const batchBytes = 64 * 1024;
const highWaterBytes = 256 * 1024;
const coalesceMs = 4;

type WriteBatch = (bytes: Uint8Array, done: () => void) => void;
type Schedule = (run: () => void) => () => void;

const scheduleBatch: Schedule = (run) => {
  const timer = setTimeout(run, coalesceMs);
  return () => clearTimeout(timer);
};

// xterm parses bytes asynchronously. Queue small writes into bounded batches
// instead of serializing WebSocket decryption behind each xterm callback.
export class TerminalOutput {
  private chunks: Uint8Array[] = [];
  private queuedBytes = 0;
  private writing = false;
  private cancelScheduled?: () => void;
  private waiters: Array<() => void> = [];
  private disposed = false;

  constructor(private readonly write: WriteBatch, private readonly schedule: Schedule = scheduleBatch) {}

  enqueue(bytes: Uint8Array): Promise<void> | undefined {
    if (this.disposed || bytes.byteLength === 0) return;
    this.chunks.push(bytes);
    this.queuedBytes += bytes.byteLength;
    if (this.queuedBytes >= highWaterBytes) return this.flush();
    if (this.queuedBytes >= batchBytes) this.pump();
    else this.scheduleNext();
  }

  flush(): Promise<void> {
    if (this.disposed || (!this.writing && this.queuedBytes === 0)) return Promise.resolve();
    const done = new Promise<void>((resolve) => this.waiters.push(resolve));
    this.pump();
    return done;
  }

  dispose(): void {
    this.disposed = true;
    this.cancelScheduled?.();
    this.cancelScheduled = undefined;
    this.chunks = [];
    this.queuedBytes = 0;
    this.releaseWaiters();
  }

  private scheduleNext(): void {
    if (this.writing || this.cancelScheduled || this.disposed) return;
    this.cancelScheduled = this.schedule(() => {
      this.cancelScheduled = undefined;
      this.pump();
    });
  }

  private pump(): void {
    if (this.writing || this.disposed || this.queuedBytes === 0) return;
    this.cancelScheduled?.();
    this.cancelScheduled = undefined;
    let count = 1;
    let size = this.chunks[0].byteLength;
    while (count < this.chunks.length && size + this.chunks[count].byteLength <= batchBytes) {
      size += this.chunks[count++].byteLength;
    }
    const parts = this.chunks.splice(0, count);
    let bytes = parts[0];
    if (count > 1) {
      bytes = new Uint8Array(size);
      let offset = 0;
      for (const chunk of parts) {
        bytes.set(chunk, offset);
        offset += chunk.byteLength;
      }
    }
    this.queuedBytes -= bytes.byteLength;
    this.writing = true;
    this.write(bytes, () => {
      this.writing = false;
      if (this.disposed || this.queuedBytes === 0) this.releaseWaiters();
      else if (this.waiters.length > 0 || this.queuedBytes >= batchBytes) this.pump();
      else this.scheduleNext();
    });
  }

  private releaseWaiters(): void {
    for (const done of this.waiters.splice(0)) done();
  }
}

// xterm applies resize synchronously but parses writes asynchronously.
// Drain only on an actual resize so metadata cannot split a pending batch.
export async function resizeTerminalAfterOutput(
  terminal: { cols: number; rows: number; resize(cols: number, rows: number): void },
  output: TerminalOutput,
  cols: number,
  rows: number,
  isCurrent: () => boolean,
): Promise<void> {
  if (cols === terminal.cols && rows === terminal.rows) return;
  await output.flush();
  if (isCurrent()) terminal.resize(cols, rows);
}
