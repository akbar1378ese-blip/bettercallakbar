import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { theme as antdTheme } from 'antd';
import type { ThemeConfig } from 'antd';

const STORAGE_DARK = 'dark-mode';
const STORAGE_ULTRA = 'isUltraDarkThemeEnabled';
const STORAGE_COLOR = 'bca-color-theme';

export type ThemeMode = 'light' | 'dark' | 'ultra';
export type ColorTheme = 'aero' | 'midnight' | 'emerald' | 'amethyst' | 'crimson' | 'amber' | 'graphite';

export const COLOR_THEMES: ColorTheme[] = ['aero', 'midnight', 'emerald', 'amethyst', 'crimson', 'amber', 'graphite'];

interface PaletteTokens {
  primaryDark: string;
  primaryLight: string;
  darkBg: string;
  ultraBg: string;
  darkContainer: string;
  ultraContainer: string;
  darkElevated: string;
  ultraElevated: string;
}

const PALETTES: Record<ColorTheme, PaletteTokens> = {
  aero: {
    primaryDark: '#60a5fa',
    primaryLight: '#3b82f6',
    darkBg: '#1a1b1f',
    ultraBg: '#000000',
    darkContainer: '#23252b',
    ultraContainer: '#101013',
    darkElevated: '#2d2f37',
    ultraElevated: '#1a1a1e',
  },
  midnight: {
    primaryDark: '#818cf8',
    primaryLight: '#4f46e5',
    darkBg: '#070b1e',
    ultraBg: '#030512',
    darkContainer: '#141c3a',
    ultraContainer: '#0a1028',
    darkElevated: '#1b2550',
    ultraElevated: '#121a3a',
  },
  emerald: {
    primaryDark: '#34d399',
    primaryLight: '#047857',
    darkBg: '#04231f',
    ultraBg: '#021411',
    darkContainer: '#0b3a33',
    ultraContainer: '#072b25',
    darkElevated: '#0f4a41',
    ultraElevated: '#0b3a33',
  },
  amethyst: {
    primaryDark: '#c084fc',
    primaryLight: '#7c3aed',
    darkBg: '#1a0b2e',
    ultraBg: '#0e051a',
    darkContainer: '#2a1548',
    ultraContainer: '#1e0f36',
    darkElevated: '#351b5c',
    ultraElevated: '#2a1548',
  },
  crimson: {
    primaryDark: '#fb7185',
    primaryLight: '#be123c',
    darkBg: '#2a0b16',
    ultraBg: '#18060c',
    darkContainer: '#421326',
    ultraContainer: '#2d0d1a',
    darkElevated: '#52182f',
    ultraElevated: '#3a1021',
  },
  amber: {
    primaryDark: '#fbbf24',
    primaryLight: '#b45309',
    darkBg: '#2a1608',
    ultraBg: '#180c04',
    darkContainer: '#40220f',
    ultraContainer: '#2c170a',
    darkElevated: '#4f2a12',
    ultraElevated: '#3a1e0d',
  },
  graphite: {
    primaryDark: '#94a3b8',
    primaryLight: '#475569',
    darkBg: '#0b0f14',
    ultraBg: '#05070a',
    darkContainer: '#161d26',
    ultraContainer: '#0f141a',
    darkElevated: '#1f2933',
    ultraElevated: '#161d26',
  },
};

function normalizeColorTheme(value: string | null): ColorTheme {
  return COLOR_THEMES.includes(value as ColorTheme) ? (value as ColorTheme) : 'aero';
}

function readBool(key: string, fallback: boolean): boolean {
  const raw = localStorage.getItem(key);
  if (raw === null) return fallback;
  return raw === 'true';
}

function applyDom(isDark: boolean, isUltra: boolean, colorTheme: ColorTheme) {
  document.body.setAttribute('class', isDark ? 'dark' : 'light');
  const root = document.documentElement;
  root.setAttribute('data-mode', !isDark ? 'light' : isUltra ? 'ultra' : 'dark');
  root.setAttribute('data-color-theme', colorTheme);
  if (isUltra) {
    root.setAttribute('data-theme', 'ultra-dark');
  } else {
    root.removeAttribute('data-theme');
  }
  const msg = document.getElementById('message');
  if (msg) msg.className = isDark ? 'dark' : 'light';
}

/* Applied at module load so the document uses the right theme before React mounts. */
const initialDark = readBool(STORAGE_DARK, true);
const initialUltra = readBool(STORAGE_ULTRA, false);
const initialColor = normalizeColorTheme(localStorage.getItem(STORAGE_COLOR));
applyDom(initialDark, initialUltra, initialColor);

const DARK_LAYOUT_TOKENS = {
  bodyBg: '#1a1b1f',
  headerBg: '#15161a',
  headerColor: '#ffffff',
  footerBg: '#1a1b1f',
  siderBg: '#15161a',
  triggerBg: '#23252b',
  triggerColor: '#ffffff',
};
const DARK_MENU_TOKENS = {
  darkItemBg: '#15161a',
  darkSubMenuItemBg: '#1a1b1f',
  darkPopupBg: '#23252b',
};
const DARK_CARD_TOKENS = {
  colorBorderSecondary: 'rgba(255, 255, 255, 0.06)',
};
const STATISTIC_TOKENS = {
  contentFontSize: 17,
  titleFontSize: 11,
};

export function buildAntdThemeConfig(isDark: boolean, isUltra: boolean, colorTheme: ColorTheme = 'aero'): ThemeConfig {
  const palette = PALETTES[colorTheme] ?? PALETTES.aero;
  if (isDark && isUltra) {
    return {
      algorithm: antdTheme.darkAlgorithm,
      token: {
        colorBgBase: '#0a0a0a',
        colorBgLayout: '#0a0a0a',
        colorBgContainer: '#111111',
        colorBgElevated: '#181818',
        colorPrimary: '#a3a3a3',
        colorInfo: '#a3a3a3',
        colorLink: '#c4c4c4',
        colorLinkHover: '#e5e5e5',
        colorTextLightSolid: '#0a0a0a',
        colorBorder: '#2a2a2a',
        colorBorderSecondary: '#1f1f1f',
        borderRadius: 12,
        borderRadiusLG: 16,
        fontFamily: "'Vazirmatn', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
        boxShadowSecondary: '0 10px 30px rgba(0, 0, 0, 0.6)',
      },
      components: {
        Layout: {
          bodyBg: '#0a0a0a',
          headerBg: '#101010',
          headerColor: '#f5f5f5',
          footerBg: '#0a0a0a',
          siderBg: '#0d0d0d',
          triggerBg: '#151515',
          triggerColor: '#f5f5f5',
        },
        Menu: {
          darkItemBg: '#0d0d0d',
          darkSubMenuItemBg: '#0a0a0a',
          darkPopupBg: '#161616',
          itemBorderRadius: 10,
          itemMarginInline: 8,
          itemMarginBlock: 4,
          activeBarBorderWidth: 0,
        },
        Card: {
          colorBorderSecondary: '#1f1f1f',
          headerBg: 'transparent',
        },
        Statistic: STATISTIC_TOKENS,
      },
    };
  }
  if (!isDark) {
    return {
      algorithm: antdTheme.defaultAlgorithm,
      token: {
        colorPrimary: palette.primaryLight,
        colorInfo: palette.primaryLight,
        borderRadius: 12,
        borderRadiusLG: 16,
        colorBgLayout: '#eef2f7',
        colorBgContainer: '#ffffff',
        fontFamily: "'Vazirmatn', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
        boxShadowSecondary: '0 8px 24px rgba(15, 23, 42, 0.08)',
      },
      components: {
        Layout: {
          bodyBg: '#eef2f7',
          headerBg: '#ffffff',
          siderBg: '#ffffff',
        },
        Menu: {
          itemBorderRadius: 10,
          itemMarginInline: 8,
          itemMarginBlock: 4,
          activeBarBorderWidth: 0,
        },
        Card: {
          headerBg: 'transparent',
        },
        Statistic: STATISTIC_TOKENS,
      },
    };
  }

  /*
   * Keep the approved Aero dark/ultra token set identical to v3.3.16 for the
   * default palette; colored themes derive their surface tokens from the palette.
   */
  if (colorTheme === 'aero') {
    return {
      algorithm: antdTheme.darkAlgorithm,
      token: {
        colorBgBase: isUltra ? palette.ultraBg : palette.darkBg,
        colorBgLayout: isUltra ? palette.ultraBg : palette.darkBg,
        colorBgContainer: isUltra ? palette.ultraContainer : palette.darkContainer,
        colorBgElevated: isUltra ? palette.ultraElevated : palette.darkElevated,
        colorPrimary: palette.primaryDark,
        colorInfo: palette.primaryDark,
        borderRadius: 12,
        borderRadiusLG: 16,
        fontFamily: "'Vazirmatn', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
        boxShadowSecondary: '0 10px 30px rgba(0, 0, 0, 0.35)',
      },
      components: {
        Layout: isUltra
          ? {
              bodyBg: '#000000',
              headerBg: '#050507',
              headerColor: '#ffffff',
              footerBg: '#000000',
              siderBg: '#050507',
              triggerBg: '#1a1a1e',
              triggerColor: '#ffffff',
            }
          : DARK_LAYOUT_TOKENS,
        Menu: {
          ...(isUltra
            ? { darkItemBg: '#050507', darkSubMenuItemBg: '#000000', darkPopupBg: '#101013' }
            : DARK_MENU_TOKENS),
          itemBorderRadius: 10,
          itemMarginInline: 8,
          itemMarginBlock: 4,
          activeBarBorderWidth: 0,
        },
        Card: {
          colorBorderSecondary: isUltra ? 'rgba(255, 255, 255, 0.04)' : DARK_CARD_TOKENS.colorBorderSecondary,
          headerBg: 'transparent',
        },
        Statistic: STATISTIC_TOKENS,
      },
    };
  }

  const bg = isUltra ? palette.ultraBg : palette.darkBg;
  const container = isUltra ? palette.ultraContainer : palette.darkContainer;
  const elevated = isUltra ? palette.ultraElevated : palette.darkElevated;
  return {
    algorithm: antdTheme.darkAlgorithm,
    token: {
      colorBgBase: bg,
      colorBgLayout: bg,
      colorBgContainer: container,
      colorBgElevated: elevated,
      colorPrimary: palette.primaryDark,
      colorInfo: palette.primaryDark,
      borderRadius: 12,
      borderRadiusLG: 16,
      fontFamily: "'Vazirmatn', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
      boxShadowSecondary: '0 10px 30px rgba(0, 0, 0, 0.35)',
    },
    components: {
      Layout: {
        bodyBg: bg,
        headerBg: bg,
        headerColor: '#ffffff',
        footerBg: bg,
        siderBg: container,
        triggerBg: elevated,
        triggerColor: '#ffffff',
      },
      Menu: {
        darkItemBg: container,
        darkSubMenuItemBg: bg,
        darkPopupBg: elevated,
        itemBorderRadius: 10,
        itemMarginInline: 8,
        itemMarginBlock: 4,
        activeBarBorderWidth: 0,
      },
      Card: {
        ...DARK_CARD_TOKENS,
        headerBg: 'transparent',
      },
      Statistic: STATISTIC_TOKENS,
    },
  };
}

export function pauseAnimationsUntilLeave(elementId: string): void {
  document.documentElement.setAttribute('data-theme-animations', 'off');
  const el = document.getElementById(elementId);
  if (!el) return;
  const restore = () => {
    document.documentElement.removeAttribute('data-theme-animations');
    el.removeEventListener('mouseleave', restore);
    el.removeEventListener('touchend', restore);
  };
  el.addEventListener('mouseleave', restore);
  el.addEventListener('touchend', restore);
}

interface ThemeContextValue {
  isDark: boolean;
  isUltra: boolean;
  mode: ThemeMode;
  setMode: (mode: ThemeMode) => void;
  colorTheme: ColorTheme;
  setColorTheme: (theme: ColorTheme) => void;
  toggleTheme: () => void;
  toggleUltra: () => void;
  antdThemeConfig: ThemeConfig;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [isDark, setIsDark] = useState<boolean>(initialDark);
  const [isUltra, setIsUltra] = useState<boolean>(initialUltra);
  const [colorTheme, setColorThemeState] = useState<ColorTheme>(initialColor);

  useEffect(() => {
    applyDom(isDark, isUltra, colorTheme);
    localStorage.setItem(STORAGE_DARK, String(isDark));
    localStorage.setItem(STORAGE_ULTRA, String(isUltra));
    localStorage.setItem(STORAGE_COLOR, colorTheme);
  }, [isDark, isUltra, colorTheme]);

  const toggleTheme = useCallback(() => setIsDark((v) => !v), []);
  const toggleUltra = useCallback(() => setIsUltra((v) => !v), []);

  const setColorTheme = useCallback((next: ColorTheme) => {
    setColorThemeState(normalizeColorTheme(next));
  }, []);

  const setMode = useCallback((next: ThemeMode) => {
    if (next === 'light') {
      setIsDark(false);
      setIsUltra(false);
    } else if (next === 'ultra') {
      setIsDark(true);
      setIsUltra(true);
    } else {
      setIsDark(true);
      setIsUltra(false);
    }
  }, []);

  const mode: ThemeMode = !isDark ? 'light' : isUltra ? 'ultra' : 'dark';

  const antdThemeConfig = useMemo(
    () => buildAntdThemeConfig(isDark, isUltra, colorTheme),
    [isDark, isUltra, colorTheme],
  );

  const value = useMemo<ThemeContextValue>(
    () => ({
      isDark,
      isUltra,
      mode,
      setMode,
      colorTheme,
      setColorTheme,
      toggleTheme,
      toggleUltra,
      antdThemeConfig,
    }),
    [isDark, isUltra, mode, setMode, colorTheme, setColorTheme, toggleTheme, toggleUltra, antdThemeConfig],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error('useTheme must be used inside <ThemeProvider>');
  return ctx;
}
