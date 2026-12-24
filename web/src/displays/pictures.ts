// The eight pictures of a picture PIN (spec 04B, "a picture or symbol PIN for nonreaders"). Each stands
// for one digit, 1 to 8, so the server keeps a picture PIN exactly like any other PIN. Each has a plain
// name for screen readers, and a shape that differs from the others even without colour.
export type Picture = { digit: string; name: string; shapes: string[] };

export const PICTURES: Picture[] = [
  { digit: '1', name: 'Sun', shapes: ['M12 7a5 5 0 1 0 0.01 0Z', 'M12 1v3M12 20v3M1 12h3M20 12h3M4.2 4.2l2.1 2.1M17.7 17.7l2.1 2.1M4.2 19.8l2.1-2.1M17.7 6.3l2.1-2.1'] },
  { digit: '2', name: 'Moon', shapes: ['M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5Z'] },
  { digit: '3', name: 'Star', shapes: ['M12 2.5l2.9 6.2 6.6.8-4.9 4.6 1.3 6.6L12 17.4 6.1 20.7l1.3-6.6L2.5 9.5l6.6-.8Z'] },
  { digit: '4', name: 'Heart', shapes: ['M12 21C4 14.5 2.5 11 2.5 8A5 5 0 0 1 12 6a5 5 0 0 1 9.5 2c0 3-1.5 6.5-9.5 13Z'] },
  { digit: '5', name: 'Tree', shapes: ['M12 2l7 9h-4l5 7H4l5-7H5Z', 'M11 18h2v4h-2Z'] },
  { digit: '6', name: 'Fish', shapes: ['M2 12c3-5 9-6 14-3l5-3v12l-5-3c-5 3-11 2-14-3Z', 'M7 11.5v.01'] },
  { digit: '7', name: 'House', shapes: ['M2.5 11.5L12 3l9.5 8.5H19V21H5v-9.5Z', 'M10 21v-6h4v6'] },
  { digit: '8', name: 'Flower', shapes: ['M12 9.5a2.5 2.5 0 1 0 0.01 0Z', 'M12 2a3 3 0 0 1 0 5 3 3 0 0 1 0-5ZM12 17a3 3 0 0 1 0 5 3 3 0 0 1 0-5ZM2 12a3 3 0 0 1 5 0 3 3 0 0 1-5 0ZM17 12a3 3 0 0 1 5 0 3 3 0 0 1-5 0Z'] },
];

export const pictureName = (digit: string) => PICTURES.find((p) => p.digit === digit)?.name ?? '';

/** The words for a picture PIN so far, for a screen reader: "Sun, Star, Heart". */
export const pinWords = (pin: string) => [...pin].map(pictureName).filter(Boolean).join(', ');
