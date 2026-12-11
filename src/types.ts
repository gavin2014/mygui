export type PanelAppearance = {
  panelTheme: 'dark' | 'mint' | 'blue' | 'warm';
  panelTransparency: number;
};

export type Preferences = PanelAppearance & {
  launchAtLogin: boolean;
  automaticUpdates: boolean;
  panelShortcut: string;
  pinShortcut: string;
  captureShortcut: string;
  translationProvider: 'free' | 'custom';
  myMemoryEmail: string;
  translationUrl: string;
  translationModel: string;
  translationTarget: string;
};

export type SettingsSnapshot = { settings: Preferences; shortcutError: string | null; startupError: string | null };
export type OcrResult = { text: string; lines: number; elapsed_ms: number };

export function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

