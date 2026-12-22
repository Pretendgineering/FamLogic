// What switching a tool on or off, or hiding a shortcut, will do, in plain words,
// so nobody has to guess who is affected before they save.
import type { Tool } from '../api/client';

export function whatItDoes(t: Pick<Tool, 'label' | 'enabled' | 'available'>, admin: boolean): string {
  if (!t.available) return 'Still being built.';
  if (t.enabled) return admin ? `On for everyone in this group. Switching it off stops ${t.label} for all of them and pauses its alerts; nothing is deleted.` : 'On for this group.';
  return admin ? `Off. Switching it on lets people in this group who have permission use ${t.label}.` : 'Off for this group. A Group Admin can switch it on.';
}

export function shortcutNote(t: Pick<Tool, 'hidden' | 'enabled'>): string {
  if (t.hidden) return 'Your shortcut is hidden. Nobody else is affected, and it does not change what you may use.';
  return t.enabled ? 'Hiding your shortcut affects only you.' : '';
}

export const toolCount = (list: Tool[]): string => {
  const on = list.filter((t) => t.enabled).length;
  return on === 0 ? 'No tools are on yet.' : `${on} ${on === 1 ? 'tool is' : 'tools are'} on.`;
};
