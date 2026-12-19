// macOS's Accessibility and Screen Recording can only be turned on by the person, in System
// Settings: no app can switch them on itself, not even with a dialog. So in the desktop app, when
// Setup asks for one (the office shows macOS's own request and opens the pane), the app also floats
// a guide beside System Settings with the steps and Hive Deck to drag into the list
// (desktop/guide.go). Setup keeps checking, and once macOS allows it the guide closes and the app
// comes back to the front. In a browser there's no app, and Setup's own note says what to do.

import { sendToApp } from './outside';

/** The permissions the app has a guide for: Setup's ids for them. */
const GUIDED = new Set(['accessibility', 'screen-recording']);

/** The permission whose guide is open, if one is. */
let guiding: string | null = null;

/** Opens the app's guide for a permission Setup just asked for. Says whether it did. */
export function openPermissionGuide(id: string): boolean {
  if (!sendToApp || !GUIDED.has(id)) return false;
  guiding = id;
  sendToApp(`hive-deck:permission-guide:${id}`);
  return true;
}

/** Whether a guide is open, so Setup looks more often meanwhile. */
export function guidingPermission(): boolean {
  return guiding !== null;
}

/** After each check: closes the guide, and brings the app back, once its permission is allowed. */
export function permissionChecked(items: readonly { id: string; found: { ok: boolean } }[]): void {
  if (!guiding || !sendToApp) return;
  if (items.find((i) => i.id === guiding)?.found.ok) {
    guiding = null;
    sendToApp('hive-deck:permission-guide:done');
  }
}
