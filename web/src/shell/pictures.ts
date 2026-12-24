// Picture icons for Easy Viewing: literal, colourful drawings of what each place is, for
// children who cannot read yet and for grandparents. Same ids as places.ts. Each is a few
// filled shapes on a 24 by 24 grid. These colours are fixed on purpose (the style guide's
// Icons rule): a picture does not follow the theme, and it never carries meaning alone, as
// the label is always beside it.
export interface Shape {
  d: string;
  fill: string;
}

export const pictures: Record<string, Shape[]> = {
  home: [
    { d: 'M3 11.5 12 3l9 8.5v9.5H3z', fill: '#e8b04a' },
    { d: 'M2 12 12 2.8 22 12l-1.2 1.2L12 5.4 3.2 13.2z', fill: '#c0392b' },
    { d: 'M10 21v-6h4v6z', fill: '#7a4a2a' },
  ],
  calendar: [
    { d: 'M3 5h18v16H3z', fill: '#f4f1ea' },
    { d: 'M3 5h18v4H3z', fill: '#d9453b' },
    { d: 'M7 12h3v3H7zM14 12h3v3h-3z', fill: '#4a7fd4' },
  ],
  chat: [
    { d: 'M3 4h18v13H10l-5 4v-4H3z', fill: '#4fb3a5' },
    { d: 'M7 8h10v1.6H7zM7 11.5h6v1.6H7z', fill: '#ffffff' },
  ],
  map: [
    { d: 'M12 2a7 7 0 0 0-7 7c0 5 7 13 7 13s7-8 7-13a7 7 0 0 0-7-7z', fill: '#d9453b' },
    { d: 'M12 6.2a2.8 2.8 0 1 0 0 5.6 2.8 2.8 0 0 0 0-5.6z', fill: '#ffffff' },
  ],
  tasks: [
    { d: 'M4 3h16v18H4z', fill: '#f4f1ea' },
    { d: 'M7 11.5l3 3 6-6.5-1.4-1.3-4.6 5-1.6-1.6z', fill: '#3d9a4f' },
    { d: 'M7 17h10v1.6H7z', fill: '#9aa0a6' },
  ],
  meals: [
    { d: 'M3 14h18a9 9 0 0 1-18 0z', fill: '#e8b04a' },
    { d: 'M5 12c0-3 3-5 7-5s7 2 7 5z', fill: '#d9453b' },
    { d: 'M11 3h2v3h-2z', fill: '#3d9a4f' },
  ],
  safety: [
    { d: 'M12 2 4 5v6c0 5 3.5 9 8 11 4.5-2 8-6 8-11V5z', fill: '#4a7fd4' },
    { d: 'M8.5 12l2.5 2.5 4.5-5-1.4-1.3-3.1 3.4-1.1-1.1z', fill: '#ffffff' },
  ],
  profiles: [
    { d: 'M3 5h18v14H3z', fill: '#f4f1ea' },
    { d: 'M8.5 8.5a2.2 2.2 0 1 0 0 4.4 2.2 2.2 0 0 0 0-4.4zM4.8 17c.4-2.4 7-2.4 7.4 0z', fill: '#d98b3a' },
    { d: 'M14 9h5v1.5h-5zM14 12.5h5V14h-5z', fill: '#9aa0a6' },
  ],
  maintenance: [
    { d: 'M14.7 6.3a4 4 0 0 0-5 5L3 18l3 3 6.7-6.7a4 4 0 0 0 5-5l-2.4 2.4-2.6-.6-.6-2.6z', fill: '#7a8794' },
    { d: 'M3 18l3 3 1.6-1.6-3-3z', fill: '#d9453b' },
  ],
  trips: [
    { d: 'M3 8h18v12H3z', fill: '#d98b3a' },
    { d: 'M8.5 8V5h7v3h-1.8V6.8h-3.4V8z', fill: '#7a4a2a' },
    { d: 'M3 13h18v1.6H3z', fill: '#7a4a2a' },
  ],
  ledger: [
    { d: 'M3 7h16a2 2 0 0 1 2 2v9H5a2 2 0 0 1-2-2z', fill: '#3d9a4f' },
    { d: 'M15.5 11.5h5v3h-5z', fill: '#e8b04a' },
  ],
  tools: [
    { d: 'M4 4h7v7H4z', fill: '#d9453b' },
    { d: 'M13 4h7v7h-7z', fill: '#e8b04a' },
    { d: 'M4 13h7v7H4z', fill: '#4a7fd4' },
    { d: 'M13 13h7v7h-7z', fill: '#3d9a4f' },
  ],
  groups: [
    { d: 'M16 4.5a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4zM22 20c0-3.5-3-5-6-5s-6 1.5-6 5z', fill: '#4fb3a5' },
    { d: 'M8 5.5a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4zM2 21c0-3.5 3-5.5 6-5.5s6 2 6 5.5z', fill: '#d98b3a' },
  ],
  settings: [
    { d: 'M4 6h16v2H4zM4 16h16v2H4z', fill: '#9aa0a6' },
    { d: 'M14 3.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM8 13.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z', fill: '#4a7fd4' },
  ],
};
