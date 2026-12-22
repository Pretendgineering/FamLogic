/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest';

// A row of tabs on a narrow phone wraps onto a second row on both clients: none is hidden off the
// edge and nothing scrolls sideways. Web: `.tabs` has flex-wrap and no horizontal scrolling.
// Android: FamTabs is a FlowRow.
const tabs = import.meta.glob('./Tabs.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const android = import.meta.glob('../../../android/core/src/main/kotlin/org/famlogic/core/ui/Navigation.kt', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;

describe('tabs on a narrow screen', () => {
  it('wrap on the web instead of scrolling sideways', () => {
    const src = Object.values(tabs)[0];
    expect(src).toMatch(/flex-wrap:\s*wrap/);
    expect(src).not.toMatch(/overflow-x:\s*(auto|scroll)/);
  });
  it('wrap on Android too', () => {
    const src = Object.values(android)[0];
    expect(src).toMatch(/fun FamTabs[\s\S]*?FlowRow\(/);
  });
});
