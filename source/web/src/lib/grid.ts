/** Panah kiri/kanan di isian: pindah sel hanya bila kursor sudah di tepi atau seluruh isi terpilih. */
export const leavesCell = (dir: 1 | -1, start: number, end: number, len: number) =>
	(start === 0 && end === len) || (start === end && start === (dir < 0 ? 0 : len));
