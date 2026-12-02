/** Bytes in a kilobyte and a megabyte as shown: binary, like the server's limits (20 << 20 is "20 MB"). */
const KB = 1 << 10;
const MB = 1 << 20;

/**
 * A file's size, in the reader's words: "340 kB", "2.4 MB". Counts in
 * 1024s so a size and a limit given as `limit / MB` agree: a file at the
 * limit reads as the limit.
 */
export function fmtBytes(bytes: number, locale?: string): string {
  const mb = bytes >= MB;
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: mb ? "megabyte" : "kilobyte",
    maximumFractionDigits: mb && bytes < 10 * MB ? 1 : 0,
  }).format(Math.max(1, mb ? bytes / MB : bytes / KB));
}

/** A size limit in whole megabytes, for "at most {{mb}} MB". */
export function limitMB(bytes: number): number {
  return Math.floor(bytes / MB);
}
