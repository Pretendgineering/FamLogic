// How a guided step's clock looks and how it tells the person time is up. This is the person's choice on this device, kept
// on the device and never sent anywhere. Expiry only tells; it never finishes or skips a step.

export type ClockStyle = 'ring' | 'bar' | 'face';

export interface GuidedPrefs {
  clock: ClockStyle;
  /** A still "time is up" note beside the clock. On unless turned off, so a cue is never sound alone. */
  visual: boolean;
  /** A short soft tone. Off until chosen. */
  sound: boolean;
  /** A short vibration where the device has one. Off until chosen. */
  touch: boolean;
}

export const defaultPrefs: GuidedPrefs = { clock: 'ring', visual: true, sound: false, touch: false };
export const prefsKey = 'famlogic.guided.cues';

export const clockStyles: { id: ClockStyle; label: string }[] = [
  { id: 'ring', label: 'Ring' },
  { id: 'bar', label: 'Bar' },
  { id: 'face', label: 'Clock face' },
];

/** Reads saved choices defensively: anything missing or odd falls back to the default for that one choice. */
export function readGuidedPrefs(store: Pick<Storage, 'getItem'> | undefined): GuidedPrefs {
  let raw: unknown = null;
  try {
    raw = JSON.parse(store?.getItem(prefsKey) ?? 'null');
  } catch {
    raw = null;
  }
  const o = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  return {
    clock: o.clock === 'bar' || o.clock === 'face' || o.clock === 'ring' ? o.clock : defaultPrefs.clock,
    visual: typeof o.visual === 'boolean' ? o.visual : defaultPrefs.visual,
    sound: typeof o.sound === 'boolean' ? o.sound : defaultPrefs.sound,
    touch: typeof o.touch === 'boolean' ? o.touch : defaultPrefs.touch,
  };
}

export function saveGuidedPrefs(store: Pick<Storage, 'setItem'> | undefined, p: GuidedPrefs): void {
  try {
    store?.setItem(prefsKey, JSON.stringify(p));
  } catch {
    // A device that cannot keep it simply asks again next time.
  }
}

/**
 * The path of the part of a clock face that is still left, drawn from twelve o'clock round to where the time
 * used has reached, like a kitchen timer disc. The drawing is a circle of radius r around (cx, cy).
 */
export function leftWedge(used: number, cx: number, cy: number, r: number): string {
  const u = Math.min(1, Math.max(0, used));
  if (u >= 1) return '';
  if (u <= 0) return `M ${cx} ${cy - r} A ${r} ${r} 0 1 1 ${cx - 0.001} ${cy - r} Z`;
  const a = 2 * Math.PI * u;
  const x = cx + r * Math.sin(a);
  const y = cy - r * Math.cos(a);
  const large = 1 - u > 0.5 ? 1 : 0;
  return `M ${cx} ${cy} L ${x.toFixed(2)} ${y.toFixed(2)} A ${r} ${r} 0 ${large} 1 ${cx} ${cy - r} Z`;
}

/** Plays the chosen cues for a step whose time is up. Anything a device lacks is quietly skipped. */
export function playCues(p: GuidedPrefs, env: { vibrate?: (pattern: number[]) => boolean; beep?: () => void }): void {
  if (p.touch) env.vibrate?.([200, 100, 200]);
  if (p.sound) env.beep?.();
}

/** One soft tone through the browser's audio, for a moment. Returns nothing if audio is not there. */
export function softBeep(): void {
  try {
    const Ctx = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctx) return;
    const ctx = new Ctx();
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.frequency.value = 660;
    gain.gain.value = 0.08;
    osc.connect(gain);
    gain.connect(ctx.destination);
    osc.start();
    osc.stop(ctx.currentTime + 0.35);
    osc.onended = () => void ctx.close();
  } catch {
    // No audio here; the visual note still shows.
  }
}
