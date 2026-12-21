# Crafty Sea Otter design system

Dec 20, 2026 · Status: proposal for review

This document turns the [brand guide](brand-guide.md) into values a developer and an illustrator can use directly: colour tokens, fonts, spacing, components, logo requirements, and the character sheet and image prompts for Otto, the mascot. Where it changes a brand-guide value, section 10 lists the change and the reason.

Contents: 1 Principles · 2 Color · 3 Typography · 4 Layout and styling · 5 Components · 6 Logo · 7 Otto character sheet · 8 Image prompts · 9 Accessibility and dark mode · 10 Changes from the brand guide · 11 Open decisions

## 1. Principles

1. **Two registers, one palette.** Marketing surfaces are warm and carry the mascot. Product surfaces (docs, card pages, search, the CLI) are calm, dense and exact. Both use the same colours and fonts, so they read as one product.
2. **The mascot stays on marketing surfaces.** Otto appears on the homepage, social posts, stickers, slides and web empty states. He never appears in docs pages, CLI output, error messages, warnings, security advisories, card pages, the card schema or API responses.
3. **Data looks like data.** Package ids, versions, hashes, commands and dates are set in the monospace face with tabular numerals. Nothing decorative touches them.
4. **Colour never carries meaning alone.** Every status, activity label and card kind is a word first. Colour and icon repeat the word.
5. **Card text is untrusted.** Components render card fields as plain text, never as HTML. No component styles text based on what the card text says.
6. **Plain terms in the interface.** Labels say `card`, `dataset`, `submission`. The otter vocabulary (rock, pouch, raft) is for marketing copy only.

| Surface | Register | Mascot | Display font | Background |
| --- | --- | --- | --- | --- |
| Homepage, landing pages | Marketing | Yes | Fredoka | Cream |
| Social cards, stickers, slides | Marketing | Yes | Fredoka | Cream or Deep Sea |
| Web empty states (no results, nothing synced) | Marketing, small | Yes, spot size | None | Theme surface |
| Docs, spec, reference | Product | No | None (Inter headings) | Foam |
| Card pages, search results | Product | No | None | Foam |
| Errors, warnings | Product | No | None | Theme surface |
| Security advisories | Product, serious | No | None | Theme surface |
| CLI output | Product | No | Terminal font | Terminal |

## 2. Color

### 2.1 Brand palette

The six brand colours from the brand guide are kept unchanged. Four neutrals are added so product pages do not sit on a saturated background and so borders and muted text pass contrast.

| Name | Hex | Role |
| --- | --- | --- |
| Deep Sea | `#12343B` | Primary text on light themes. Surface colour on the dark theme. Outline colour for the mascot and icons. |
| Kelp Teal | `#1F6F6B` | Primary brand colour. Links, primary buttons, focus ring on the light theme. Water in mascot art. |
| Otter Brown | `#6B4A32` | Otto's fur. Secondary accent. Display headings on Cream. |
| Cream | `#F6EDDD` | Marketing page background. Otto's face mask. Primary text on the dark theme. Sunken panels on product pages. |
| Rock Gray | `#8A8F93` | The rock. Decorative graphics only. Not a text colour and not a UI border (2.8:1 on Cream). |
| Sunset Gold | `#E8A33D` | Accent: highlights, call-to-action button, focus ring on the dark theme. Never text on a light background. |
| Foam (new) | `#FCF8F0` | Page background for docs and product pages. A lighter Cream. |
| Ink (new) | `#0C2227` | Page background on the dark theme. Terminal background. |
| Pebble (new) | `#80878B` | Strong border for inputs and controls. Rock Gray darkened to reach 3:1 on every light surface. |
| Slate (new) | `#586B70` | Muted text on light surfaces. |

Supporting tints and shades used by the mascot:

| Name | Hex | Role |
| --- | --- | --- |
| Dark Fur | `#4E3522` | Fur shadow tone, paws, hind feet, tail tip |
| Nose Brown | `#2E1F15` | Nose |
| Rock Shadow | `#6F7478` | Lower edge of the rock. The pouch rock. |
| Rock Light | `#B4B8BB` | Highlight on the rock |
| Vein | `#C9CCCE` | The pale band on Otto's rock |
| Water Light | `#6FC7BF` | Wave lines. Link colour on the dark theme. |

### 2.2 Design tokens

Use the tokens, not the raw hex values, in page CSS. The dark theme applies when the system asks for it, and a `data-theme` attribute on `<html>` overrides the system setting.

```css
:root {
  color-scheme: light;
  --cso-bg: #FCF8F0;              /* page */
  --cso-surface: #FFFFFF;         /* cards, tables */
  --cso-surface-raised: #FFFFFF;  /* menus, dialogs; adds shadow */
  --cso-surface-sunken: #F6EDDD;  /* side panels, table headers */
  --cso-border: #E0D5C1;          /* decorative dividers */
  --cso-border-strong: #80878B;   /* inputs, controls: 3:1 or better */
  --cso-text: #12343B;
  --cso-text-secondary: #3D565C;
  --cso-text-muted: #586B70;
  --cso-link: #1F6F6B;
  --cso-link-hover: #17534F;
  --cso-accent: #E8A33D;
  --cso-on-accent: #12343B;
  --cso-primary: #1F6F6B;         /* primary button fill */
  --cso-primary-hover: #17534F;
  --cso-on-primary: #FFFFFF;
  --cso-focus: #1F6F6B;
  --cso-code-bg: #F3EADA;
  --cso-heading-display: #6B4A32; /* Fredoka headings on marketing pages */

  /* card status */
  --cso-status-active-fg: #23693F;      --cso-status-active-bg: #E3F1E6;
  --cso-status-deprecated-fg: #7A5200;  --cso-status-deprecated-bg: #FBEFD0;
  --cso-status-suspended-fg: #9A4A0C;   --cso-status-suspended-bg: #FCE6D2;
  --cso-status-yanked-fg: #A32A22;      --cso-status-yanked-bg: #FBE3DF;
  --cso-status-removed-fg: #4F5B5F;     --cso-status-removed-bg: #E9E9E6;

  /* activity label */
  --cso-activity-active-fg: #1F6F6B;    --cso-activity-active-bg: #DDEFEC;
  --cso-activity-quiet-fg: #33608A;     --cso-activity-quiet-bg: #E1EBF4;
  --cso-activity-stale-fg: #6B4A32;     --cso-activity-stale-bg: #EFE3D6;
  --cso-activity-archived-fg: #4F5B5F;  --cso-activity-archived-bg: #E9E9E6;

  /* card kind */
  --cso-kind-package-fg: #12343B;       --cso-kind-package-bg: #EFE6D4;
  --cso-kind-platform-fg: #3B4FA0;      --cso-kind-platform-bg: #E4E8F7;
  --cso-kind-stdlib-fg: #6E3F8F;        --cso-kind-stdlib-bg: #EFE4F5;

  /* callouts */
  --cso-note-bg: #E4F1EF;      --cso-note-title: #17534F;      --cso-note-bar: #1F6F6B;
  --cso-warning-bg: #FBEFD0;   --cso-warning-title: #7A5200;   --cso-warning-bar: #B87A12;
  --cso-advisory-bg: #FBE3DF;  --cso-advisory-title: #A32A22;  --cso-advisory-bar: #A32A22;

  /* syntax */
  --cso-syn-comment: #586B70; --cso-syn-keyword: #6E3F8F; --cso-syn-string: #23693F;
  --cso-syn-number: #7A5200;  --cso-syn-function: #33608A;
}

@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { /* dark values below */ } }

:root[data-theme="dark"] {
  color-scheme: dark;
  --cso-bg: #0C2227;
  --cso-surface: #12343B;
  --cso-surface-raised: #1A444C;
  --cso-surface-sunken: #0A1C20;
  --cso-border: #2B555D;
  --cso-border-strong: #7F9BA0;
  --cso-text: #F6EDDD;
  --cso-text-secondary: #C9D3D0;
  --cso-text-muted: #9DB0B1;
  --cso-link: #6FC7BF;
  --cso-link-hover: #9BDDD6;
  --cso-accent: #E8A33D;
  --cso-on-accent: #0C2227;
  --cso-primary: #6FC7BF;
  --cso-primary-hover: #9BDDD6;
  --cso-on-primary: #0C2227;
  --cso-focus: #E8A33D;
  --cso-code-bg: #0A1C20;
  --cso-heading-display: #D9B38F;

  --cso-status-active-fg: #7FD3A0;      --cso-status-active-bg: #143A2A;
  --cso-status-deprecated-fg: #F0C36A;  --cso-status-deprecated-bg: #3D3010;
  --cso-status-suspended-fg: #F5A56B;   --cso-status-suspended-bg: #43260F;
  --cso-status-yanked-fg: #FF9A90;      --cso-status-yanked-bg: #4A1A17;
  --cso-status-removed-fg: #B4BCBD;     --cso-status-removed-bg: #263A3F;

  --cso-activity-active-fg: #6FC7BF;    --cso-activity-active-bg: #123F3D;
  --cso-activity-quiet-fg: #9CC3E8;     --cso-activity-quiet-bg: #1B3550;
  --cso-activity-stale-fg: #D9B38F;     --cso-activity-stale-bg: #3B2A1C;
  --cso-activity-archived-fg: #B4BCBD;  --cso-activity-archived-bg: #263A3F;

  --cso-kind-package-fg: #F6EDDD;       --cso-kind-package-bg: #1F4A52;
  --cso-kind-platform-fg: #AEB9F2;      --cso-kind-platform-bg: #262F5E;
  --cso-kind-stdlib-fg: #D6B0EE;        --cso-kind-stdlib-bg: #3D2650;

  --cso-note-bg: #123F3D;      --cso-note-title: #9BDDD6;      --cso-note-bar: #6FC7BF;
  --cso-warning-bg: #3D3010;   --cso-warning-title: #F0C36A;   --cso-warning-bar: #E8A33D;
  --cso-advisory-bg: #4A1A17;  --cso-advisory-title: #FF9A90;  --cso-advisory-bar: #FF9A90;

  --cso-syn-comment: #9DB0B1; --cso-syn-keyword: #D6B0EE; --cso-syn-string: #7FD3A0;
  --cso-syn-number: #F0C36A;  --cso-syn-function: #9CC3E8;
}
```

The `@media` block must repeat the dark values (CSS has no way to share them without a preprocessor). The starter in section 5.11 shows the full pattern.

The token prefix is `--cso-`. It is an identifier in code, like the `cso` command alias; it is not a short name for the product in prose.

### 2.3 Meaning of the status colours

| Group | Value | Hue | Icon (16 px, beside the word) |
| --- | --- | --- | --- |
| Card status | `active` | Green | Filled circle |
| Card status | `deprecated` | Amber | Clock |
| Card status | `suspended` | Orange | Pause bars |
| Card status | `yanked` | Red | Triangle with exclamation mark |
| Card status | `removed` | Gray | Circle with a slash |
| Activity | `active` | Teal | Three rising bars, all filled |
| Activity | `quiet` | Blue | Three bars, one filled |
| Activity | `stale` | Brown | Three bars, none filled |
| Activity | `archived` | Gray | Box |
| Kind | `package` | Neutral (Deep Sea on sand) | Cube |
| Kind | `platform` | Indigo | Window |
| Kind | `stdlib` | Plum | Braces |

Status `active` is green and activity `active` is teal on purpose, so the two words are not mistaken for one fact. Red is used only for `yanked` and for security advisories.

### 2.4 Contrast results

All figures are WCAG 2 contrast ratios computed from the hex values with a script, not estimated. Body text needs 4.5:1. Large text (24 px regular or 18.66 px bold and larger) and UI graphics need 3:1.

**Light theme text**

| Foreground | on Foam `#FCF8F0` | on Surface `#FFFFFF` | on Cream `#F6EDDD` | on Code `#F3EADA` |
| --- | --- | --- | --- | --- |
| Text `#12343B` | 12.55 | 13.29 | 11.44 | 11.13 |
| Text secondary `#3D565C` | 7.39 | 7.82 | 6.73 | 6.55 |
| Text muted `#586B70` | 5.28 | 5.60 | 4.82 | 4.69 |
| Link `#1F6F6B` | 5.59 | 5.92 | 5.10 | 4.96 |
| Link hover `#17534F` | 8.31 | 8.80 | 7.57 | 7.37 |
| Otter Brown `#6B4A32` | 7.48 | 7.92 | 6.82 | 6.64 |
| Border strong `#80878B` (needs 3:1) | 3.44 | 3.65 | 3.14 | 3.06 |
| Focus ring `#1F6F6B` (needs 3:1) | 5.59 | 5.92 | 5.10 | 4.96 |

**Dark theme text**

| Foreground | on Ink `#0C2227` | on Surface `#12343B` | on Raised `#1A444C` | on Code `#0A1C20` |
| --- | --- | --- | --- | --- |
| Text `#F6EDDD` | 14.19 | 11.44 | 9.15 | 15.07 |
| Text secondary `#C9D3D0` | 10.77 | 8.68 | 6.94 | 11.43 |
| Text muted `#9DB0B1` | 7.28 | 5.87 | 4.70 | 7.73 |
| Link `#6FC7BF` | 8.32 | 6.71 | 5.37 | 8.83 |
| Link hover `#9BDDD6` | 10.76 | 8.68 | 6.94 | 11.42 |
| Display heading `#D9B38F` | 8.48 | 6.83 | 5.47 | 9.00 |
| Border strong `#7F9BA0` (needs 3:1) | 5.57 | 4.49 | 3.59 | 5.92 |
| Focus ring `#E8A33D` (needs 3:1) | 7.64 | 6.16 | 4.93 | 8.12 |

**Buttons**

| Pairing | Ratio |
| --- | --- |
| White on Kelp Teal `#1F6F6B` (primary, light) | 5.92 |
| White on `#17534F` (primary hover, light) | 8.80 |
| Deep Sea on Sunset Gold `#E8A33D` (accent, light) | 6.16 |
| Deep Sea on `#F0B65C` (accent hover) | 7.31 |
| Ink on `#6FC7BF` (primary, dark) | 8.32 |
| Ink on `#9BDDD6` (primary hover, dark) | 10.76 |
| Ink on Sunset Gold (accent, dark) | 7.64 |
| White on `#A32A22` (destructive, light) | 7.21 |
| Ink on `#FF9A90` (destructive, dark) | 8.07 |

**Pills: foreground on its own tint, then the weakest result on any theme surface (used for outline pills and plain coloured labels)**

| Token | Light fg on tint | Light fg, weakest surface | Dark fg on tint | Dark fg, weakest surface |
| --- | --- | --- | --- | --- |
| status active | 5.69 | 5.71 | 7.03 | 5.94 |
| status deprecated | 6.05 | 5.96 | 7.81 | 6.44 |
| status suspended | 5.18 | 5.38 | 6.88 | 5.30 |
| status yanked | 5.89 | 6.21 | 7.08 | 5.20 |
| status removed | 5.77 | 6.04 | 6.18 | 5.50 |
| activity active | 4.97 | 5.10 | 5.87 | 5.37 |
| activity quiet | 5.47 | 5.68 | 6.81 | 5.76 |
| activity stale | 6.27 | 6.82 | 7.04 | 5.47 |
| activity archived | 5.77 | 6.04 | 6.18 | 5.50 |
| kind package | 10.72 | 11.44 | 8.37 | 9.15 |
| kind platform | 6.11 | 6.43 | 6.68 | 5.58 |
| kind stdlib | 6.17 | 6.52 | 7.10 | 5.72 |

The weakest light surface is Cream; the weakest dark surface is Raised.

**Callouts**

| Pairing | Light | Dark |
| --- | --- | --- |
| Body text on note tint | 11.47 | 10.02 |
| Body text on warning tint | 11.62 | 11.10 |
| Body text on advisory tint | 10.86 | 12.46 |
| Title on note tint | 7.60 | 7.60 |
| Title on warning tint | 6.05 | 7.81 |
| Title on advisory tint | 5.89 | 7.08 |
| Link (hover colour) on note / warning / advisory tint | 7.60 / 7.69 / 7.19 | 7.60 / 8.42 / 9.44 |
| Warning bar `#B87A12` (graphic, needs 3:1) on Foam / on its tint | 3.40 / 3.15 | n/a (bar uses Gold, 5.98 on tint) |

Links inside callouts use `--cso-link-hover` as their resting colour so they keep a wide margin on the tints.

**Syntax colours on the code background**

| Role | Light on `#F3EADA` | Dark on `#0A1C20` |
| --- | --- | --- |
| Comment, prompt | 4.69 | 7.73 |
| Keyword | 6.35 | 9.42 |
| String | 5.56 | 9.77 |
| Number | 5.80 | 10.60 |
| Function | 5.53 | 9.49 |

**Pairings that are not allowed for text**

| Pairing | Ratio | Rule |
| --- | --- | --- |
| Rock Gray on white | 3.27 | Graphics and large text only |
| Rock Gray on Foam | 3.08 | Graphics only |
| Rock Gray on Cream | 2.81 | Fails 3:1. Decorative only. |
| Sunset Gold on white / Foam / Cream | 2.16 / 2.04 / 1.86 | Never text or a meaningful icon on light backgrounds |
| Border `#E0D5C1` on light surfaces | 1.22 to 1.45 | Decorative dividers only. Anything a user must see to operate a control uses the strong border. |
| Otter Brown on Kelp Teal | 1.34 | Never place the full-colour otter directly on teal without a Cream or Deep Sea outline |
| Otter Brown on Deep Sea | 1.68 | Same. Use the reversed mark on dark backgrounds (section 6). |

To recheck after any palette change:

```python
def lum(h):
    r, g, b = (int(h[i:i+2], 16) / 255 for i in (1, 3, 5))
    f = lambda c: c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4
    return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)

def contrast(a, b):
    hi, lo = sorted((lum(a), lum(b)), reverse=True)
    return (hi + 0.05) / (lo + 0.05)
```

### 2.5 Terminal palette

The CLI prints with the 16 standard ANSI colour roles and bold. It never emits 256-colour or true-colour codes and never sets a background colour, so output follows the user's terminal theme. The table below is the palette for terminal samples on the website and for an optional terminal theme people can install. Ratios are against the theme background.

| ANSI | Role | Dark theme (bg `#0C2227`, fg `#F6EDDD` 14.19) | Ratio | Light theme (bg `#FCF8F0`, fg `#12343B` 12.55) | Ratio |
| --- | --- | --- | --- | --- | --- |
| 0 | black | `#12343B` | 1.24 (background use only) | `#12343B` | 12.55 |
| 1 | red | `#E8756A` | 5.64 | `#A32A22` | 6.81 |
| 2 | green | `#7FD3A0` | 9.21 | `#23693F` | 6.27 |
| 3 | yellow | `#E8A33D` | 7.64 | `#7A5200` | 6.53 |
| 4 | blue | `#7FB2E5` | 7.38 | `#33608A` | 6.23 |
| 5 | magenta | `#C79BE6` | 7.27 | `#6E3F8F` | 7.16 |
| 6 | cyan | `#6FC7BF` | 8.32 | `#1F6F6B` | 5.59 |
| 7 | white | `#D9D2C3` | 10.96 | `#586B70` | 5.28 |
| 8 | bright black | `#6F8C91` | 4.58 | `#5C6F73` | 4.99 |
| 9 | bright red | `#FF9A90` | 8.07 | `#8A1F18` | 8.66 |
| 10 | bright green | `#A5E6BD` | 11.50 | `#1B5231` | 8.63 |
| 11 | bright yellow | `#F5C26B` | 10.06 | `#5E3F00` | 9.06 |
| 12 | bright blue | `#A9CDF2` | 9.97 | `#274B6D` | 8.57 |
| 13 | bright magenta | `#DDBDF3` | 9.93 | `#573170` | 9.54 |
| 14 | bright cyan | `#9BDDD6` | 10.76 | `#17534F` | 8.31 |
| 15 | bright white | `#FCF8F0` | 15.56 | `#3D565C` | 7.39 |

What the CLI uses each role for:

| Role | Use in `otto` output |
| --- | --- |
| Default foreground | All body text, summaries, guidance |
| Bold | Package names, section headings in `otto show` |
| Cyan (6) | `package_id` values and dataset ids |
| Green (2) | `active` status, successful verification, `synced` |
| Yellow (3) | Warnings; `deprecated`; `quiet`; `guidance_stale`; overlay-sourced facts |
| Red (1) | Errors; `yanked`; `suspended`; advisories |
| Blue (4) | `platform` kind |
| Magenta (5) | `stdlib` kind |
| Bright black (8) | Secondary facts: dates, counts, hashes; `stale`, `archived`, `removed` |
| Not used | Black (0), white (7), bright colours 9 to 15, all background colours, blink, italics |

Rules:

- Colour is off when `NO_COLOR` is set to a non-empty value, when standard output is not a terminal, when `TERM=dumb`, and always with `--json`.
- Every coloured word is also printed as a word. Output with colour stripped reads the same.
- No emoji, no mascot art, no spinners with characters in CLI output.
- Text that comes from a card is never coloured or styled from its own content. Escape and control characters in card text are removed before printing, so a card cannot inject terminal codes. (See open decision 6.)

## 3. Typography

### 3.1 Families

The brand guide's three families are kept. All are free, open-licensed and self-hostable.

| Role | Family | Weights | Licence | Fallback stack |
| --- | --- | --- | --- | --- |
| Display: wordmark, marketing headlines | Fredoka (variable, weight axis) | 600 (SemiBold); 500 for subheads | SIL Open Font License 1.1 | `"Fredoka", ui-rounded, "SF Pro Rounded", "Nunito", system-ui, sans-serif` |
| Body, UI, docs headings | Inter (variable, version 4 or later) | 400, 500, 600 | SIL Open Font License 1.1 | `"Inter", system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif` |
| Code, CLI samples, ids, hashes | JetBrains Mono (variable) | 400; 700 only for bold terminal output | SIL Open Font License 1.1 | `"JetBrains Mono", ui-monospace, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace` |

Hosting rules:

- Self-host WOFF2 files from the site's own origin. Do not load fonts from a third-party font service.
- Ship the variable files, subset to Latin and Latin Extended, with `font-display: swap`.
- Keep each family's `OFL.txt` next to its font files.
- Preload Inter only. Fredoka loads only on marketing pages.

Usage rules:

- Fredoka is for the wordmark and marketing headlines only. It never appears in docs, card pages, tables or the interface.
- Docs headings are Inter SemiBold.
- No italics for emphasis in the interface; use weight 600. Italic is allowed in running docs prose.
- Turn ligatures off in code (`font-variant-ligatures: none`) so `!=`, `->` and `<=` show exactly as typed.

### 3.2 Type scale (web)

Base size is 16 px (1 rem). Sizes are fixed steps, not fluid, except the hero.

| Token | Use | Font | Size / line height | Weight | Letter spacing |
| --- | --- | --- | --- | --- | --- |
| `display-xl` | Homepage hero | Fredoka | 56 / 60 px (40 / 44 below 640 px) | 600 | -0.01em |
| `display-lg` | Marketing section heads | Fredoka | 40 / 44 px (32 / 36 below 640 px) | 600 | -0.01em |
| `display-md` | Marketing subheads, social card text | Fredoka | 28 / 34 px | 500 | 0 |
| `h1` | Docs page title | Inter | 32 / 40 px | 600 | -0.015em |
| `h2` | Docs section | Inter | 24 / 32 px | 600 | -0.01em |
| `h3` | Docs subsection, card name on card page | Inter | 20 / 28 px | 600 | -0.005em |
| `h4` | Minor heading, card name in lists | Inter | 16 / 24 px | 600 | 0 |
| `body-lg` | Marketing lead paragraph | Inter | 18 / 28 px | 400 | 0 |
| `body` | Default text | Inter | 16 / 26 px | 400 | 0 |
| `small` | Table cells, card metadata, side navigation | Inter | 14 / 22 px | 400 | 0 |
| `caption` | Pills, labels, table column heads | Inter | 12 / 16 px | 600 | 0.02em |
| `code` | Code blocks, terminal samples | JetBrains Mono | 14 / 22 px | 400 | 0 |
| `code-inline` | Inline code | JetBrains Mono | 0.875em | 400 | 0 |

- Maximum line length for prose is 72 characters (`max-width: 45rem` at 16 px).
- Paragraph spacing is 16 px. Headings have 32 px above and 8 px below (`h2`), 24 px above and 8 px below (`h3`).
- Uppercase is used only for `caption` column heads in tables. Pills keep the lowercase value from the schema (`active`, `stdlib`).
- Text below 12 px is not used.

### 3.3 Numerals

- Tables, card metadata, counts and dates use tabular, lining numerals: `font-variant-numeric: tabular-nums lining-nums`.
- Numeric columns are right-aligned. Version numbers, dates and hashes are left-aligned.
- Versions, tags, commit hashes, `package_id` values and sizes are set in JetBrains Mono, which has a slashed zero by default.
- Where a number in Inter could be misread (ids, keys), add `font-feature-settings: "zero"` for a slashed zero.
- Dates are ISO form, `2026-12-01`. No relative dates ("3 days ago") in tables; they may appear as secondary text beside the ISO date.
- Large counts use a thin separator matching the page locale in prose and no abbreviation in tables (`12,480`, not `12.5k`).

## 4. Layout and styling

### 4.1 Spacing

A 4 px base. Use only these steps.

| Token | Value | Typical use |
| --- | --- | --- |
| `--cso-space-1` | 4 px | Icon to label gap, pill padding (vertical 2 px is the one exception) |
| `--cso-space-2` | 8 px | Gap between pills, tight stacks |
| `--cso-space-3` | 12 px | Table cell padding, input padding |
| `--cso-space-4` | 16 px | Card padding (compact), paragraph spacing |
| `--cso-space-5` | 24 px | Card padding (default), grid gutter |
| `--cso-space-6` | 32 px | Section spacing in docs |
| `--cso-space-7` | 48 px | Between page sections |
| `--cso-space-8` | 64 px | Marketing section spacing |
| `--cso-space-9` | 96 px | Hero vertical padding |

### 4.2 Radii, borders, elevation

| Token | Value | Use |
| --- | --- | --- |
| `--cso-radius-sm` | 4 px | Inline code, keyword chips |
| `--cso-radius-md` | 8 px | Buttons, inputs, code blocks, callouts |
| `--cso-radius-lg` | 12 px | Cards, panels, dialogs |
| `--cso-radius-xl` | 20 px | Marketing panels, hero illustration frame |
| `--cso-radius-pill` | 999 px | Status, activity and kind pills |

- Borders are 1 px solid. Dividers and card outlines use `--cso-border`. Inputs, checkboxes and outline buttons use `--cso-border-strong`.
- Product pages are flat. Cards use a border, not a shadow.
- Two shadows only, both for things that float above the page:

| Token | Value | Use |
| --- | --- | --- |
| `--cso-shadow-1` | `0 1px 2px rgb(18 52 59 / 0.08), 0 2px 8px rgb(18 52 59 / 0.06)` | Menus, popovers, hover on marketing cards |
| `--cso-shadow-2` | `0 4px 12px rgb(18 52 59 / 0.10), 0 12px 32px rgb(18 52 59 / 0.10)` | Dialogs |

- On the dark theme, elevation is shown by the lighter Raised surface plus a 1 px border. Shadows use `rgb(0 0 0 / 0.4)` at the same offsets.

### 4.3 Grid and widths

| Item | Value |
| --- | --- |
| Breakpoints | 640, 768, 1024, 1280 px |
| Page gutter | 16 px below 640; 24 px to 1024; 32 px above |
| Marketing max width | 1200 px, 12 columns, 24 px gutter |
| Docs layout max width | 1280 px: side navigation 264 px, content up to 720 px, on-page contents 216 px |
| Prose max width | 45 rem (720 px) |
| Card grid | Minimum card width 320 px; `repeat(auto-fill, minmax(320px, 1fr))`, 24 px gap |
| Search results | Single column list, max width 880 px |
| Tap target | 44 by 44 px minimum on touch; 32 px high minimum for dense desktop controls |

### 4.4 Iconography

Icons share the mascot's construction: even outlines with round ends.

| Property | Value |
| --- | --- |
| Grid | 24 by 24 px, 2 px padding (20 px live area); a 16 px set redrawn on a 16 px grid for pills |
| Stroke | 2 px at 24 px; 1.5 px at 16 px. One weight per icon. |
| Caps and joins | Round |
| Corners | 2 px radius on outer corners at 24 px |
| Fill | None. Outlined only. The single exception is the filled status dot. |
| Colour | `currentColor`. Icons take the colour of their label. |
| Style | Geometric, plain objects. No faces, no otters, no rocks in interface icons. |
| Base set | Lucide (ISC licence) matches these rules and may be used as the starting set (open decision 7). |
| Accessibility | Decorative icons get `aria-hidden="true"`. An icon without a visible label needs an accessible name. |

The mascot is not an icon. Do not put Otto's head on buttons, in navigation items or beside status labels.

### 4.5 Motion

| Token | Value | Use |
| --- | --- | --- |
| `--cso-duration-fast` | 120 ms | Hover, focus, pressed states |
| `--cso-duration-base` | 200 ms | Menus, disclosure, tab change |
| `--cso-duration-slow` | 320 ms | Dialogs, page-level panels |
| `--cso-ease` | `cubic-bezier(0.2, 0, 0, 1)` | Everything entering or moving |
| `--cso-ease-exit` | `cubic-bezier(0.4, 0, 1, 1)` | Elements leaving |

- Animate opacity and transform only.
- Product pages have no decorative motion. Search results and tables appear without animation.
- On marketing pages Otto may bob gently: 6 px of vertical travel, 4 s per cycle. Any loop that runs longer than 5 seconds needs a visible pause control.
- With `prefers-reduced-motion: reduce`: all transitions drop to 0.01 ms, the bob and any parallax stop, and nothing autoplays.

## 5. Components

### 5.1 Package card

One component with two layouts: a compact card for grids and lists, and the full card page.

**Compact card (top to bottom)**

| Row | Content | Style |
| --- | --- | --- |
| 1 | Kind pill, then card name. Status pill at the right edge, shown only when status is not `active`. | Name: `h4`. Pills: `caption`. |
| 2 | `package_id` | `code` at 13 px, muted colour. Never truncated in the middle; wrap instead. |
| 3 | Summary | `small`, primary text, clamped to 2 lines. |
| 4 | Keywords | Chips: 12 px Inter 500, 1 px `--cso-border-strong` outline, radius 4 px, no fill. At most 8 (the schema cap); show 5 and "+3". |
| 5 | Facts line, separated by a middle dot | `small`, secondary colour, tabular numerals. See below. |

Facts line by kind:

| Kind | Facts line |
| --- | --- |
| `package` | Latest tag in mono (`v1.5.0`) · release date (`2026-12-01`) · activity pill · `38 dependents` · languages and platforms |
| `platform` | Availability (`macOS 10.15+ · iOS 13.0+`) · vendor · languages. No release, no activity pill, no stars. |
| `stdlib` | Language and import path in mono (`net/http`) · availability when the card has it. No release, no activity pill. |

Container: `--cso-surface`, 1 px `--cso-border`, radius 12 px, padding 24 px (16 px in dense lists). Hover and focus change the border to `--cso-border-strong`; no lift, no shadow on product pages. The whole card is one link, with the name as its accessible name.

State rules:

| State | Display |
| --- | --- |
| `active` | No status pill on compact cards. The card page always shows the status pill. |
| `deprecated` | Amber pill. When `replaced_by` or an alternative exists, a line under the summary: "Replaced by" plus the linked id. |
| `suspended` | Orange pill and a 3 px left border in the status colour. Install command shown as text without a copy button. |
| `yanked` | Red pill, 3 px left border, and an advisory callout above the card body on the card page. No copy button on the install command. |
| `removed` | Gray pill. Name and summary in muted colour. Not shown in default lists. |
| `guidance_stale` | Text label "guidance written for v1.2.0" in the warning title colour beside the guidance heading. |
| No guidance | The words `guidance: none` in muted mono, as the CLI prints them. Never hide the section. |
| Overlay-sourced release | The word "local check" in a neutral outline chip beside the tag. |
| Local card (`source: local`) | A neutral outline chip "local" beside the kind pill. |
| Availability deprecated or obsoleted | The platform entry reads `macOS 10.15 to 14 (deprecated)` in the warning title colour. |

**Card page (top to bottom)**

1. Header: kind pill, name (`h1`), status pill, `package_id` in mono with a copy button.
2. Summary (`body-lg`).
3. Facts table, two columns: for packages, repo link, licence, latest release (tag, date, commit short hash, notes link), activity pill with the numbers behind it (stars, forks, commits in 90 days, releases in 12 months, public dependents), languages, platforms, runtime. For built-ins, vendor, docs link, availability per platform as a small table (platform, introduced, deprecated, obsoleted, replaced by), Linux distribution package names, source index and observed date.
4. Install (packages) or Use (built-ins): a code block per ecosystem or language.
5. Keywords and modules.
6. Guidance: `use_when`, `avoid_when`, `alternatives`, integration, pitfalls. Each as a plain list. The guidance source (`repo`, `maintainer`, `evaluator`) and `written_for_release` appear under the heading in `small` muted text. For built-in cards, `avoid_when` and `alternatives` come first.
7. Pairs with and depends on: linked ids.
8. History link.

Every card field is rendered as text. URLs are linked only when they are `https` and come from a URL field of the schema, never by scanning text.

### 5.2 Search results list

- A search field at the top with filter controls beneath it: language, platform, module, keyword, activity, status, built-ins (include, only, exclude). Filters are shown as removable chips once set.
- Results are a single-column list of compact cards at 16 px padding, separated by 1 px dividers rather than boxed, max width 880 px.
- Order matches `otto find` exactly. The page does not offer a different default sort.
- Built-in cards come first under a `caption` group heading "Built in", at most 5, each showing its first `avoid_when` line in `small` secondary text. Packages follow under the heading "Packages".
- A count line above the list: "23 results" in `small` muted text, with the active filters restated in words.
- Matched words are shown in weight 600, not with a background highlight.
- Empty result: a spot illustration (section 8, g1) at 160 px, the line "No cards match these filters.", and the nearest valid keywords as links. Docs and error pages use the same text without the illustration.

### 5.3 Code blocks and terminal samples

| Property | Code block | Terminal sample |
| --- | --- | --- |
| Use | Source code, JSON, YAML | Commands and their output |
| Background | `--cso-code-bg` (follows the theme) | Ink `#0C2227` in both themes |
| Text | `--cso-text`, syntax tokens from section 2.2 | `#F6EDDD`, ANSI colours from the dark column of section 2.5 |
| Border | 1 px `--cso-border` | None on light theme; 1 px `--cso-border` on dark theme |
| Radius | 8 px | 8 px |
| Padding | 16 px | 16 px |
| Font | JetBrains Mono 14 / 22 px, ligatures off | Same |
| Header | Optional file name or language, `caption`, muted | None. No fake window buttons. |
| Prompt | n/a | `$ ` in bright black, marked `user-select: none` so it is not copied |
| Copy button | Top right, icon plus the word "Copy" | Copies commands only, not output |
| Overflow | Horizontal scroll; no wrapping. The block is focusable (`tabindex="0"`) so keyboard users can scroll. | Same |

Inline code: `--cso-code-bg` background, radius 4 px, padding 1 px 4 px, 0.875em, no border.

Sample content should be real: use output that matches the spec's formats, not invented decorations.

### 5.4 Buttons

| Variant | Light | Dark | Use |
| --- | --- | --- | --- |
| Primary | Kelp Teal fill, white text | `#6FC7BF` fill, Ink text | One main action per view |
| Accent | Sunset Gold fill, Deep Sea text | Sunset Gold fill, Ink text | Marketing call to action only. At most one per page. |
| Secondary | Transparent, 1 px `--cso-border-strong`, `--cso-text` | Same tokens | Other actions |
| Quiet | No border, link-coloured text | Same tokens | Inline actions, toolbar |
| Destructive | `#A32A22` fill, white text | `#FF9A90` fill, Ink text | Revoke a key, delete |

- Height 40 px (32 px small, 48 px large on marketing pages). Horizontal padding 16 px. Radius 8 px. Label: Inter 600, 14 px (16 px large).
- Labels are verbs in sentence case: "Create API key", "Copy".
- Hover uses the hover tokens. Pressed darkens the fill by one more step and moves nothing.
- Disabled: 50% opacity, `cursor: not-allowed`, still focusable when it explains why.
- Focus: 2 px outline in `--cso-focus` with a 2 px offset, on every interactive element, shown with `:focus-visible`.

### 5.5 Badges and pills

- Shape: radius 999 px, padding 2 px 8 px, `caption` type (12 / 16 px, weight 600), lowercase schema value.
- Filled pill: the token's `-fg` on its `-bg`. A 16 px icon from section 2.3 may sit before the word with a 4 px gap.
- Status pills use the status tokens, activity pills the activity tokens, kind pills the kind tokens.
- Keyword chips are not pills: square 4 px corners, outline only, weight 500, so keywords are never mistaken for a status.
- Counts (for example unread advisories) use a neutral pill: `--cso-text` on `--cso-surface-sunken`.
- Do not invent new pill colours. A new state needs a token here first.

### 5.6 Callouts

| Type | Title | Tint and bar | Icon | Use |
| --- | --- | --- | --- | --- |
| Note | "Note" | Note tokens (teal) | Circle with "i" | Extra information |
| Warning | "Warning" | Warning tokens (amber) | Triangle | Something that can go wrong; deprecated or stale data |
| Security advisory | "Security advisory" | Advisory tokens (red) | Shield | Yanked versions, compromised packages, key rotation |

- Layout: tinted background, 4 px left bar, radius 8 px, padding 16 px, title in `small` weight 600 in the title colour, body in `--cso-text`.
- Security advisories state the affected versions, the fixed version and the action, in that order. No mascot, no illustration, no puns, no exclamation marks, no Fredoka.
- Advisories use `role="alert"` only when they appear in response to an action. Static advisories in a page are plain content with a heading.
- The mascot does not appear in any callout.

### 5.7 Tables

- Full width of the content column. Wide tables scroll horizontally inside a focusable wrapper.
- Header row: `caption` type, uppercase, muted colour, `--cso-surface-sunken` background, bottom border 1 px `--cso-border-strong`.
- Body rows: `small` type, 12 px cell padding, 1 px `--cso-border` between rows. No vertical rules. No zebra stripes; a row hover tint of `--cso-surface-sunken` is allowed on interactive tables.
- Numbers right-aligned with tabular numerals. Ids, versions and hashes in mono.
- Use real `<th scope>` cells and a `<caption>` (visually hidden when the heading above already names the table).

### 5.8 Docs page layout

- Header, 56 px high, `--cso-surface`, bottom border: the mark and single-line wordmark at the left (the only place the mark appears on a docs page), then search, theme switch and the repository link.
- Left navigation, 264 px, `small` type. The current page is shown with weight 600 and a 2 px bar in `--cso-primary`, not with colour alone.
- Content column up to 720 px on `--cso-bg`. Headings in Inter. Each `h2` and `h3` has a link anchor.
- Right column, 216 px, "On this page" list, hidden below 1280 px.
- Below 1024 px the left navigation becomes a drawer opened by a labelled button.
- A "Skip to content" link is the first focusable element.
- Footer: plain links. No mascot.
- Docs pages use no Fredoka, no illustration and no Sunset Gold fills.

### 5.9 Homepage hero

- Background Cream `#F6EDDD` on the light theme, Deep Sea `#12343B` on the dark theme. Vertical padding 96 px (48 px on small screens).
- Two columns at 1024 px and above: text in columns 1 to 6, the primary Otto illustration (section 8, b) in columns 7 to 12. On small screens the illustration comes after the text at a maximum width of 320 px.
- Headline: `display-xl`, Otter Brown on Cream (6.82:1), `#D9B38F` on Deep Sea (6.83:1).
- Subtitle: `body-lg` in `--cso-text`: "Proven building blocks for AI agents." followed by one sentence that says what the registry is in plain terms.
- Actions: one accent button ("Get started") and one secondary button ("Read the spec").
- Below the actions, a single-line terminal sample: `$ otto find "passkey auth" --lang go`.
- The illustration has `alt` text that describes it in one sentence. It is not a background image.
- At most one otter pun on the page.

### 5.10 Form inputs

- Height 40 px, radius 8 px, 1 px `--cso-border-strong`, `--cso-surface` background, 12 px horizontal padding, `body` type.
- A visible label above every input. Placeholder text is not a label and uses `--cso-text-muted`.
- Error state: border and message in the yanked foreground colour, with an icon and a sentence that says how to fix it.

### 5.11 CSS starter

Drop-in tokens and a few component classes. It assumes the fonts are self-hosted under `/fonts/`. Paste the light and dark token lists from section 2.2 where marked.

```css
@font-face { font-family: "Inter"; src: url("/fonts/InterVariable.woff2") format("woff2"); font-weight: 100 900; font-display: swap; }
@font-face { font-family: "JetBrains Mono"; src: url("/fonts/JetBrainsMono-Variable.woff2") format("woff2"); font-weight: 100 800; font-display: swap; }
@font-face { font-family: "Fredoka"; src: url("/fonts/Fredoka-Variable.woff2") format("woff2"); font-weight: 300 700; font-display: swap; }

:root {
  /* light colour tokens from section 2.2 go here */
  --cso-font-display: "Fredoka", ui-rounded, "SF Pro Rounded", "Nunito", system-ui, sans-serif;
  --cso-font-body: "Inter", system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
  --cso-font-mono: "JetBrains Mono", ui-monospace, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace;
  --cso-space-1: 4px; --cso-space-2: 8px; --cso-space-3: 12px; --cso-space-4: 16px; --cso-space-5: 24px;
  --cso-space-6: 32px; --cso-space-7: 48px; --cso-space-8: 64px; --cso-space-9: 96px;
  --cso-radius-sm: 4px; --cso-radius-md: 8px; --cso-radius-lg: 12px; --cso-radius-xl: 20px; --cso-radius-pill: 999px;
  --cso-shadow-1: 0 1px 2px rgb(18 52 59 / 0.08), 0 2px 8px rgb(18 52 59 / 0.06);
  --cso-shadow-2: 0 4px 12px rgb(18 52 59 / 0.10), 0 12px 32px rgb(18 52 59 / 0.10);
  --cso-duration-fast: 120ms; --cso-duration-base: 200ms; --cso-duration-slow: 320ms;
  --cso-ease: cubic-bezier(0.2, 0, 0, 1);
}
@media (prefers-color-scheme: dark) {
  :root:not([data-theme="light"]) { /* dark colour tokens from section 2.2 go here */ }
}
:root[data-theme="dark"] { /* the same dark colour tokens go here */ }

*, *::before, *::after { box-sizing: border-box; }
body {
  margin: 0; background: var(--cso-bg); color: var(--cso-text);
  font: 400 1rem/1.625 var(--cso-font-body);
  -webkit-text-size-adjust: 100%;
}
h1, h2, h3, h4 { font-family: var(--cso-font-body); font-weight: 600; margin: 0; }
h1 { font-size: 2rem; line-height: 2.5rem; letter-spacing: -0.015em; }
h2 { font-size: 1.5rem; line-height: 2rem; letter-spacing: -0.01em; margin-top: var(--cso-space-6); }
h3 { font-size: 1.25rem; line-height: 1.75rem; margin-top: var(--cso-space-5); }
.cso-display { font: 600 3.5rem/3.75rem var(--cso-font-display); letter-spacing: -0.01em; color: var(--cso-heading-display); }
p { margin: 0 0 var(--cso-space-4); max-width: 45rem; }
a { color: var(--cso-link); text-decoration: underline; text-underline-offset: 0.15em; }
a:hover { color: var(--cso-link-hover); }
:focus-visible { outline: 2px solid var(--cso-focus); outline-offset: 2px; border-radius: 2px; }

code, pre, .cso-mono { font-family: var(--cso-font-mono); font-variant-ligatures: none; }
code { font-size: 0.875em; background: var(--cso-code-bg); padding: 1px 4px; border-radius: var(--cso-radius-sm); }
pre {
  font-size: 0.875rem; line-height: 1.375rem; margin: 0 0 var(--cso-space-4); padding: var(--cso-space-4);
  background: var(--cso-code-bg); border: 1px solid var(--cso-border); border-radius: var(--cso-radius-md);
  overflow-x: auto;
}
pre code { background: none; padding: 0; font-size: inherit; }
pre.cso-terminal { background: #0C2227; color: #F6EDDD; border-color: transparent; }
pre.cso-terminal .cso-prompt { color: #6F8C91; user-select: none; }

.cso-btn {
  display: inline-flex; align-items: center; gap: var(--cso-space-2);
  height: 40px; padding: 0 var(--cso-space-4);
  font: 600 0.875rem/1 var(--cso-font-body); text-decoration: none; cursor: pointer;
  color: var(--cso-text); background: transparent;
  border: 1px solid var(--cso-border-strong); border-radius: var(--cso-radius-md);
  transition: background-color var(--cso-duration-fast) var(--cso-ease), border-color var(--cso-duration-fast) var(--cso-ease);
}
.cso-btn:hover { border-color: var(--cso-text); color: var(--cso-text); }
.cso-btn--primary { background: var(--cso-primary); border-color: var(--cso-primary); color: var(--cso-on-primary); }
.cso-btn--primary:hover { background: var(--cso-primary-hover); border-color: var(--cso-primary-hover); color: var(--cso-on-primary); }
.cso-btn--accent { background: var(--cso-accent); border-color: var(--cso-accent); color: var(--cso-on-accent); }
.cso-btn[disabled], .cso-btn[aria-disabled="true"] { opacity: 0.5; cursor: not-allowed; }

.cso-pill {
  display: inline-flex; align-items: center; gap: var(--cso-space-1);
  padding: 2px 8px; border-radius: var(--cso-radius-pill);
  font: 600 0.75rem/1rem var(--cso-font-body); letter-spacing: 0.02em; white-space: nowrap;
  color: var(--cso-text); background: var(--cso-surface-sunken);
}
.cso-pill[data-status="active"]     { color: var(--cso-status-active-fg);     background: var(--cso-status-active-bg); }
.cso-pill[data-status="deprecated"] { color: var(--cso-status-deprecated-fg); background: var(--cso-status-deprecated-bg); }
.cso-pill[data-status="suspended"]  { color: var(--cso-status-suspended-fg);  background: var(--cso-status-suspended-bg); }
.cso-pill[data-status="yanked"]     { color: var(--cso-status-yanked-fg);     background: var(--cso-status-yanked-bg); }
.cso-pill[data-status="removed"]    { color: var(--cso-status-removed-fg);    background: var(--cso-status-removed-bg); }
.cso-pill[data-activity="active"]   { color: var(--cso-activity-active-fg);   background: var(--cso-activity-active-bg); }
.cso-pill[data-activity="quiet"]    { color: var(--cso-activity-quiet-fg);    background: var(--cso-activity-quiet-bg); }
.cso-pill[data-activity="stale"]    { color: var(--cso-activity-stale-fg);    background: var(--cso-activity-stale-bg); }
.cso-pill[data-activity="archived"] { color: var(--cso-activity-archived-fg); background: var(--cso-activity-archived-bg); }
.cso-pill[data-kind="package"]      { color: var(--cso-kind-package-fg);      background: var(--cso-kind-package-bg); }
.cso-pill[data-kind="platform"]     { color: var(--cso-kind-platform-fg);     background: var(--cso-kind-platform-bg); }
.cso-pill[data-kind="stdlib"]       { color: var(--cso-kind-stdlib-fg);       background: var(--cso-kind-stdlib-bg); }
.cso-chip {
  display: inline-block; padding: 1px 6px; border: 1px solid var(--cso-border-strong); border-radius: var(--cso-radius-sm);
  font: 500 0.75rem/1rem var(--cso-font-body); color: var(--cso-text-secondary);
}

.cso-card {
  display: block; padding: var(--cso-space-5); color: inherit; text-decoration: none;
  background: var(--cso-surface); border: 1px solid var(--cso-border); border-radius: var(--cso-radius-lg);
  transition: border-color var(--cso-duration-fast) var(--cso-ease);
}
a.cso-card:hover { border-color: var(--cso-border-strong); color: inherit; }
.cso-card[data-status="suspended"] { border-left: 3px solid var(--cso-status-suspended-fg); }
.cso-card[data-status="yanked"]    { border-left: 3px solid var(--cso-status-yanked-fg); }
.cso-card__head { display: flex; align-items: center; gap: var(--cso-space-2); flex-wrap: wrap; }
.cso-card__name { font: 600 1rem/1.5rem var(--cso-font-body); margin: 0; }
.cso-card__id { font: 400 0.8125rem/1.25rem var(--cso-font-mono); color: var(--cso-text-muted); overflow-wrap: anywhere; }
.cso-card__summary {
  font-size: 0.875rem; line-height: 1.375rem; margin: var(--cso-space-2) 0;
  display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden;
}
.cso-card__keywords { display: flex; flex-wrap: wrap; gap: var(--cso-space-1); }
.cso-card__facts {
  display: flex; flex-wrap: wrap; align-items: center; gap: var(--cso-space-2); margin-top: var(--cso-space-3);
  font-size: 0.875rem; line-height: 1.375rem; color: var(--cso-text-secondary);
  font-variant-numeric: tabular-nums lining-nums;
}

.cso-callout {
  margin: 0 0 var(--cso-space-4); padding: var(--cso-space-4);
  border-left: 4px solid var(--cso-note-bar); border-radius: var(--cso-radius-md); background: var(--cso-note-bg);
}
.cso-callout__title { font: 600 0.875rem/1.375rem var(--cso-font-body); color: var(--cso-note-title); margin: 0 0 var(--cso-space-1); }
.cso-callout a { color: var(--cso-link-hover); }
.cso-callout--warning  { background: var(--cso-warning-bg);  border-left-color: var(--cso-warning-bar); }
.cso-callout--warning  .cso-callout__title { color: var(--cso-warning-title); }
.cso-callout--advisory { background: var(--cso-advisory-bg); border-left-color: var(--cso-advisory-bar); }
.cso-callout--advisory .cso-callout__title { color: var(--cso-advisory-title); }

table { width: 100%; border-collapse: collapse; font-size: 0.875rem; line-height: 1.375rem; font-variant-numeric: tabular-nums lining-nums; }
th, td { padding: var(--cso-space-3); text-align: left; border-bottom: 1px solid var(--cso-border); vertical-align: top; }
thead th {
  font: 600 0.75rem/1rem var(--cso-font-body); letter-spacing: 0.02em; text-transform: uppercase;
  color: var(--cso-text-muted); background: var(--cso-surface-sunken); border-bottom-color: var(--cso-border-strong);
}
td.cso-num, th.cso-num { text-align: right; }

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { transition-duration: 0.01ms !important; animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; scroll-behavior: auto !important; }
}
```

Example markup for a compact card:

```html
<a class="cso-card" href="/cards/kolonnade/portiko">
  <div class="cso-card__head">
    <span class="cso-pill" data-kind="package">package</span>
    <h3 class="cso-card__name">Portiko</h3>
  </div>
  <div class="cso-card__id">kolonnade/portiko</div>
  <p class="cso-card__summary">Passkey (WebAuthn) sign-in with an OIDC provider for Go web apps.</p>
  <div class="cso-card__keywords">
    <span class="cso-chip">auth</span><span class="cso-chip">passkeys</span><span class="cso-chip">oidc</span>
  </div>
  <div class="cso-card__facts">
    <span class="cso-mono">v1.5.0</span><span>2026-12-01</span>
    <span class="cso-pill" data-activity="active">active</span><span>38 dependents</span><span>Go</span>
  </div>
</a>
```

## 6. Logo

The logo is a mark (Otto's head and paws holding the rock) and a wordmark. Final logo files are hand-drawn vectors (SVG). Generated images are references for the drawing, not final assets.

### 6.1 Mark construction

Draw on a 64-unit square grid.

| Element | Construction |
| --- | --- |
| Head | A rounded shape 48 units wide and 42 units tall, slightly wider than tall, centred horizontally, top at unit 6. Otter Brown. |
| Ears | Two half-circles, 7 units wide, set low on the upper sides of the head at about 10 and 2 o'clock. Otter Brown. |
| Face mask | A rounded heart shape in Cream covering the lower 60% of the face: both cheeks, the muzzle, and a point rising between the eyes. |
| Eyes | Two solid ovals, 4 units wide and 5 tall, Deep Sea, 18 units apart centre to centre, on the edge where the mask meets the fur. |
| Nose | A rounded triangle, point down, 9 units wide, Nose Brown, centred below the eyes. |
| Rock | A smooth flattened oval 24 units wide and 17 tall, Rock Gray, overlapping the chin by 4 units and extending to the bottom of the grid. One pale band (Vein) crosses its upper right. |
| Paws | Two rounded nubs, 10 units wide, Dark Fur, resting on the left and right upper edges of the rock. |
| Outline | 3 units, Deep Sea, round joins, around the outer silhouette and the rock. No whiskers, no mouth line in the mark. |

The mark has no enclosing shape. For app icons and avatars, place it on a Cream rounded square (corner radius 22% of the side) with the mark at 72% of the tile width.

### 6.2 Versions

| Version | Colours | Use |
| --- | --- | --- |
| Full colour | Otter Brown, Cream, Rock Gray, Deep Sea, Dark Fur, Nose Brown | Light backgrounds: white, Foam, Cream |
| Full colour on tile | As above, on a Cream tile | App icon, avatars, any dark or coloured background |
| Mono dark | Deep Sea only. Head silhouette solid, mask and rock shown as knocked-out shapes separated by gaps of 3 units. | One-colour print, stamps, light backgrounds |
| Reversed | Cream only, same drawing as mono | Deep Sea, Ink, Kelp Teal and photographic dark backgrounds |

Never place the full-colour mark without its tile on Kelp Teal or Deep Sea: brown fur has 1.34:1 and 1.68:1 contrast against them.

### 6.3 Small sizes and favicon

| Size | Drawing |
| --- | --- |
| 64 px and above | Full mark |
| 32 px | Drop the vein and the ears' inner detail. Outline 2 px. Eyes 2 px dots. Paws stay. |
| 16 px | Head silhouette, Cream mask, two 1 px eye dots, and the rock. No outline, no paws, no nose, no vein. The rock takes the lower third and is the detail that must survive. Align every edge to the pixel grid. |

Ship the favicon as an SVG plus 16, 32 and 180 px PNG files and a 512 px maskable icon on the Cream tile. Draw the 16 px and 32 px versions by hand; do not scale the large mark down.

### 6.4 Wordmark and lockups

- "Crafty Sea Otter" in Fredoka SemiBold (600), capital first letters as written, Deep Sea on light backgrounds and Cream on dark, letter spacing -0.01em, converted to outlines in the logo files.
- Single-line lockup: mark at the left, wordmark to the right, centred vertically on the mark. The gap equals the width of the rock. The wordmark's cap height is 40% of the mark's height.
- Stacked lockup: mark above, wordmark below in two lines ("Crafty" / "Sea Otter"), centred. The gap equals the height of the rock.
- The wordmark is never set in Inter and never abbreviated.

### 6.5 Clear space and minimum sizes

| Item | Rule |
| --- | --- |
| Clear space | The height of the rock on all sides of the mark or lockup (from the brand guide) |
| Mark, digital | 24 px minimum for the standard mark; 16 px only with the 16 px drawing |
| Mark, print | 8 mm |
| Single-line lockup | 24 px mark height minimum (about 130 px wide) |
| Stacked lockup | 96 px wide minimum |
| Wordmark alone | 96 px wide minimum |

### 6.6 Do not

- Remove the rock, or replace it with another object.
- Recolour the mark outside the four versions above.
- Add gradients, shadows, glows or outlines of another colour.
- Rotate, stretch, crop or mirror the mark.
- Change Otto's expression in the mark. The mark is always neutral and content.
- Put the mark inside a sentence as a word, or use it as a bullet or button icon.
- Set the wordmark in another typeface or in all capitals.
- Place the logo on a busy photograph without the Cream tile.
- Use the mark on security advisories, error pages or CLI output.

## 7. Otto character sheet

Otto is a sea otter (*Enhydra lutris*). He is male; use he/him. He always has his rock.

### 7.1 Proportions and anatomy

| Feature | Specification |
| --- | --- |
| Overall build | Stocky and rounded. Total length is 2.5 head-heights, not counting the tail. A simplified, young-looking adult; not a baby, not a realistic adult. |
| Head | Large, round, slightly wider than tall (about 1.15 to 1). Flat-topped curve, full cheeks. No visible neck: the head meets the body in a smooth curve. |
| Ears | Small half-circles set low on the sides of the head, level with the eyes. Never pointed, never on top of the head. |
| Eyes | Two solid ovals, Deep Sea `#12343B`, set wide apart at mid-height on the face. One small white dot of highlight at the upper left of each eye. No whites of the eyes, no iris, no eyelashes, no eyebrows (except the puzzled expression, section 7.5). |
| Nose | Broad rounded triangle, point down, Nose Brown `#2E1F15`. Wider than one eye. |
| Mouth | A small shallow "w" directly under the nose, closed. A gentle smile comes from the curve of the "w", not from an open mouth. No teeth. |
| Whiskers | Three per side, short, slightly curved, starting on the muzzle and reaching just past the cheek. Drawn in Deep Sea at half the outline weight. |
| Face mask | Cream `#F6EDDD`. A rounded heart shape covering both cheeks and the muzzle, rising to a soft point between the eyes. It continues down as a small bib on the throat and upper chest. |
| Body | A soft bean shape. Belly rounded. Otter Brown `#6B4A32` with one shadow tone, Dark Fur `#4E3522`, along the underside. |
| Forepaws | Small rounded mittens, Dark Fur `#4E3522`. No separate fingers; at most three short notches for toes. No claws. |
| Hind feet | Larger, flat, webbed flippers, Dark Fur `#4E3522`, with three soft toe curves. |
| Tail | Thick, flattened, tapering to a rounded tip. About one third of the body length. Otter Brown with a Dark Fur tip. |
| Pouch | A visible curved fold of loose skin under his left forearm (Otto's own left: the viewer's right when he faces the viewer). Shown as one curved line and a slight bulge. |

### 7.2 The rock

| Feature | Specification |
| --- | --- |
| Shape | A smooth, water-worn oval, slightly flattened, about 4 wide to 3 tall. No corners, no cracks, no chips. |
| Size | About 1.5 times the width of one forepaw: clearly larger than a paw, small enough to hold in two paws. |
| Colour | Rock Gray `#8A8F93`. One shadow shape in Rock Shadow `#6F7478` along the lower edge. One small crescent highlight in Rock Light `#B4B8BB` at the upper left. |
| His mark | One thin pale band in Vein `#C9CCCE`, like a quartz vein, running diagonally across the upper right third of the rock. It is a single slightly curved line. It is never a letter, a symbol, a face or a logo. This band is what makes it his rock; it appears wherever the rock is drawn at 64 px or larger. |
| Texture | Flat fill. No speckles, no grain. |
| How he holds it | With both forepaws on his chest or belly when floating; in one raised paw when showing it. He is gentle with it. |

**The pouch rock.** A second, smaller rock (about 60% of the size of the main rock), Rock Shadow `#6F7478`, with no vein, half visible in the pouch fold under his left forearm. It appears in every full-body depiction.

### 7.3 Colour list

| Part | Hex |
| --- | --- |
| Fur | `#6B4A32` |
| Fur shadow, paws, feet, tail tip | `#4E3522` |
| Face mask and bib | `#F6EDDD` |
| Nose | `#2E1F15` |
| Eyes, outline, whiskers | `#12343B` |
| Eye highlight | `#FFFFFF` |
| Rock | `#8A8F93` |
| Rock shadow, pouch rock | `#6F7478` |
| Rock highlight | `#B4B8BB` |
| Rock vein | `#C9CCCE` |
| Water | `#1F6F6B` |
| Wave lines, ripples | `#6FC7BF` |
| Sky or glow accents | `#E8A33D` |
| Plain background | `#F6EDDD` or `#FFFFFF` |

### 7.4 Line, shading and backgrounds

- **Style:** flat vector illustration. Soft, rounded, geometric shapes.
- **Outline:** one even outline in Deep Sea `#12343B` around the silhouette and the rock, with round ends and joins. Weight is about 1.5% of the figure's height (15 px on a 1000 px figure). Inner lines (mouth, whiskers, pouch fold, toes) are half that weight.
- **Shading:** flat fills. At most one shadow tone per colour, as a clean hard-edged shape. No gradients, no soft airbrush, no texture, no individual fur strokes, no glow, no drop shadow.
- **Water:** flat Kelp Teal `#1F6F6B`, with two or three short wave lines and one ripple ring around Otto in Water Light `#6FC7BF`. He floats high: the water line crosses his sides, never his face or the rock.
- **Backgrounds:** plain Cream `#F6EDDD` or white for character art and spots. Scenes use only palette colours: teal water, Cream or Sunset Gold `#E8A33D` sky, kelp in Kelp Teal and Deep Sea. No photographic or painted backgrounds.
- **Props:** rocks, kelp, water, closed shells, a flat stone tablet, other otters. No clothing, hats, glasses, tools, devices, screens or furniture.
- **Other otters:** same construction as Otto, differing in size and slightly in fur tone (`#7A5638` or `#5C3F2A`). Each holds its own plain rock without a vein. Only Otto's rock has the vein.

### 7.5 Poses and expressions

**Allowed poses**

| # | Pose | Meaning |
| --- | --- | --- |
| 1 | Floating on his back, rock held on his belly with both paws | Primary. Default for the homepage. |
| 2 | Tucking a rock into his pouch | Sync, saved |
| 3 | Holding the rock up in one paw to show it | Found a match |
| 4 | Handing a rock to another otter | Sharing, submitting |
| 5 | Comparing his rock with a stone tablet | Verification |
| 6 | Looking through a row of rocks on a kelp ledge | Searching a local dataset |
| 7 | Reaching into his pouch while ignoring other rocks nearby | Built-ins first |
| 8 | Floating in a group, paws linked | Datasets, community |
| 9 | Asleep on his back, rock held on his chest | Idle, offline |
| 10 | Holding the rock in one paw, looking at his other, empty paw | No results |

**Allowed expressions:** neutral and content (default); gentle closed-mouth smile; focused (eyes slightly narrowed, looking at the rock); curious (head tilted up to 15 degrees); puzzled (head tilted, one short brow line raised); asleep (eyes as two downward arcs); quietly proud (chin slightly raised, closed smile).

**Banned expressions:** smug, smirking, winking, sly or sideways glance, half-closed "cool" eyes, angry, crying, frightened, panicking or sweating, tongue out, open-mouth laughing, visible teeth, heart or star eyes.

**Banned poses and content:** Otto without his rock; throwing a rock; using the rock as a weapon or threat; smashing or cracking open clams, shells or any animal; eating; standing upright like a person; wearing clothes or accessories; using a computer, phone or tool other than the rock; any other animal as prey; any depiction of harm.

The brand guide lists "cracking a shell with the rock" as a pose. It is removed from the image set (see section 10). A closed shell may rest beside Otto as a prop; nothing is shown being struck or broken.

## 8. Image prompts

These prompts are written for Codex image generation with OpenAI's image model.

How to use them:

1. Generate (a), the reference sheet, first. Repeat until it passes the checklist in section 8.4. Save the accepted image as `otto-reference.png`.
2. For every later prompt, attach `otto-reference.png` as a reference image. The prompts say so.
3. Each prompt is self-contained. Paste it whole. Do not shorten the character description.
4. Review every result against section 8.4 before using it.
5. If the model cannot produce the exact pixel size named, generate at the nearest supported size with the same aspect ratio and crop.
6. Generated images are working art. The logo mark and favicon are redrawn by hand as vectors from the accepted images.

### 8.1 Prompts

**(a) Primary reference sheet**

> Character reference sheet of one cartoon sea otter named Otto, showing three full-body views of the same character side by side in one row: front view on the left, three-quarter view in the middle, side view on the right. Landscape image, 3:2 aspect ratio, 1536x1024 pixels. In all three views he sits upright in a relaxed pose, holding a smooth gray rock against his chest with both forepaws, with a neutral, calm, content expression and a closed mouth.
>
> Character details, identical in all three views: stocky, rounded build, about 2.5 head-heights long. Large round head, slightly wider than tall, with full cheeks and no visible neck. Small half-circle ears set low on the sides of the head. Eyes are two solid dark teal-black ovals (#12343B) set wide apart, each with one small white highlight dot; no eye whites, no eyelashes, no eyebrows. Broad rounded triangular nose, dark brown (#2E1F15). Small closed "w" shaped mouth under the nose. Three short whiskers on each side of the muzzle. Warm brown fur (#6B4A32) with one darker brown shadow tone (#4E3522). A cream face mask (#F6EDDD) shaped like a rounded heart covers the cheeks and muzzle and rises to a soft point between the eyes, continuing as a small cream bib on the throat. Small rounded mitten forepaws in dark brown (#4E3522), no claws, no separate fingers. Large flat webbed hind feet in dark brown (#4E3522). Thick flattened tail, about one third of the body length, tapering to a rounded tip.
>
> The rock: a smooth, water-worn, slightly flattened oval, about one and a half times the width of one paw, mid gray (#8A8F93) with a darker gray shadow (#6F7478) along its lower edge, a small lighter crescent highlight (#B4B8BB) at the upper left, and exactly one thin pale diagonal band (#C9CCCE) like a quartz vein across its upper right. Under his left forearm (his own left, which is the viewer's right in the front view) there is a visible curved fold of loose skin forming a pouch, with a second, smaller, darker gray rock (#6F7478) half tucked inside it.
>
> Style: flat vector illustration, soft rounded geometric shapes, one even dark teal outline (#12343B) with rounded ends around the silhouette and the rock, thinner inner lines, flat colour fills with at most one hard-edged shadow tone per colour. No gradients, no texture, no fur strokes, no drop shadows. Plain cream background (#F6EDDD), no water, no scenery, no ground line. No text, no labels, no letters, no numbers, no arrows, no colour swatches anywhere in the image.

**(b) Primary mascot, floating**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> One cartoon sea otter named Otto floating on his back in calm water, seen from slightly above at a three-quarter angle, head toward the upper left, feet toward the lower right. He holds a smooth gray rock on his belly with both forepaws and looks at the viewer with a calm, content expression and a gentle closed-mouth smile. Square image, 1:1 aspect ratio, 1024x1024 pixels, with Otto filling about 70% of the width and centred.
>
> Character details: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides of the head; eyes are two solid dark teal-black ovals (#12343B) set wide apart with one small white highlight dot each, no eye whites, no eyelashes; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32) with one darker shadow tone (#4E3522). Cream face mask (#F6EDDD) in a rounded heart shape over the cheeks and muzzle, rising to a point between the eyes, with a small cream bib on the throat. Small rounded mitten forepaws and large flat webbed hind feet in dark brown (#4E3522), no claws. Thick flattened tail tapering to a rounded tip.
>
> The rock is a smooth, slightly flattened oval about one and a half times the width of one paw, mid gray (#8A8F93), darker gray shadow (#6F7478) on its lower edge, a small lighter highlight (#B4B8BB) at the upper left, and exactly one thin pale diagonal band (#C9CCCE) across its upper right. Under his left forearm (his own left) a curved fold of skin forms a pouch with a second, smaller, darker gray rock (#6F7478) half tucked inside.
>
> Water: flat kelp teal (#1F6F6B) filling the lower two thirds of the image as a rounded pool shape, with one light teal ripple ring (#6FC7BF) around him and two short wave lines. The water line crosses his sides, not his face or the rock. Background above and around the water is plain cream (#F6EDDD).
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, at most one hard-edged shadow tone per colour, no gradients, no texture, no fur strokes. No text, no letters, no logos anywhere in the image.

**(c) App and logo mark, simplified**

> Use the attached image otto-reference.png as the character reference for the face, colours and rock.
>
> A simplified logo mark: the head of a cartoon sea otter named Otto seen straight from the front, with his two forepaws holding a smooth gray rock just below his chin. Head and paws only: no body, no tail, no water. Square image, 1:1 aspect ratio, 1024x1024 pixels, the mark centred and filling about 70% of the width, perfectly symmetrical left to right except for the band on the rock.
>
> Shapes: a round head slightly wider than tall in warm brown (#6B4A32); two small half-circle ears low on the upper sides; a cream face mask (#F6EDDD) shaped like a rounded heart covering the cheeks and muzzle and rising to a soft point between the eyes; two solid dark teal-black oval eyes (#12343B) set wide apart; a broad rounded triangular dark brown nose (#2E1F15), point down. No mouth line, no whiskers, no highlights in the eyes. Below the chin, a smooth flattened oval rock in mid gray (#8A8F93) about half the width of the head, overlapping the chin slightly, with exactly one thin pale diagonal band (#C9CCCE) across its upper right. Two small rounded dark brown paws (#4E3522) rest on the left and right upper edges of the rock.
>
> Style: geometric flat vector logo, thick even dark teal outline (#12343B) with rounded joins around the head and the rock, solid flat fills only, six colours in total, no gradients, no shading, no texture, no shadow. Plain white background (#FFFFFF). The expression is neutral and calm. No text, no letters, no wordmark, no border, no badge shape around it.

**(d) Favicon-scale mark**

> Use the attached image otto-reference.png as the character reference for colours only.
>
> An extremely simplified icon designed to be readable at 16 by 16 pixels: the front-facing head of a cartoon sea otter holding a rock under its chin, reduced to five flat shapes. Square image, 1:1 aspect ratio, 1024x1024 pixels, the icon centred and filling about 80% of the width.
>
> Shapes only: one rounded warm brown head shape (#6B4A32), slightly wider than tall, with two tiny half-circle ear bumps; one cream rounded heart-shaped face mask (#F6EDDD) covering the lower face; two small solid dark teal-black dots for eyes (#12343B); one smooth flattened oval gray rock (#8A8F93) across the bottom third, overlapping the chin. No outline, no nose, no mouth, no whiskers, no paws, no band on the rock, no highlights, no shading.
>
> Style: bold, minimal, geometric flat shapes with generous spacing between them, like a pixel-aligned app glyph. Solid flat fills, four colours in total, no gradients, no texture. Plain white background (#FFFFFF). No text, no letters, no border, no rounded-square tile.

**(e) Social banner, 1200x630**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> A wide social sharing banner, final size 1200x630 pixels (aspect ratio about 1.9:1). If that size is not available, make a 1536x1024 landscape image and keep every element inside the central horizontal band so it can be cropped to 1200x630. Flat cream background (#F6EDDD). The left 60% of the image is completely empty flat cream, reserved for a headline that will be added later: no objects, no shapes, no marks there.
>
> In the lower right, one cartoon sea otter named Otto floats on his back in a small rounded pool of flat kelp teal water (#1F6F6B) that runs off the right and bottom edges. He holds a smooth gray rock on his belly with both forepaws and has a calm, content expression with a gentle closed-mouth smile. He takes up about 30% of the image width.
>
> Character details: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; eyes are two solid dark teal-black ovals (#12343B) with one small white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream face mask (#F6EDDD) in a rounded heart shape over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. The rock is a smooth flattened oval, mid gray (#8A8F93), with a darker lower edge (#6F7478), a small highlight (#B4B8BB) and exactly one thin pale diagonal band (#C9CCCE). Under his left forearm (his own left) a pouch fold holds a second, smaller, darker gray rock (#6F7478).
>
> One light teal ripple ring (#6FC7BF) around him and two short wave lines. One small sunset gold circle (#E8A33D) low in the upper right as a sun, partly off the edge.
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, no gradients, no texture. No text, no letters, no logos, no watermark anywhere in the image.

**(f1) Scene: searching a local dataset**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> Scene illustration, landscape, 3:2 aspect ratio, 1536x1024 pixels. A cartoon sea otter named Otto floats upright in calm water beside a flat ledge of kelp on which eight smooth rocks of slightly different sizes and gray tones are lined up in a neat row. He holds his own rock against his chest with his left forepaw and reaches toward one rock in the row with his right forepaw, looking at the row with a focused, calm expression and a closed mouth. Nothing is highlighted yet.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream heart-shaped face mask (#F6EDDD) over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. His own rock is a smooth flattened oval, mid gray (#8A8F93), with a darker lower edge (#6F7478), a small highlight (#B4B8BB) and exactly one thin pale diagonal band (#C9CCCE). Under his left forearm (his own left) a pouch fold holds a second, smaller, darker gray rock (#6F7478).
>
> The rocks on the ledge are plain gray ovals in tones between #6F7478 and #B4B8BB with no bands and no markings. Water is flat kelp teal (#1F6F6B) with a few light teal wave lines (#6FC7BF). Kelp is flat kelp teal and dark teal (#12343B). Sky is plain cream (#F6EDDD).
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, at most one hard-edged shadow tone per colour, no gradients, no texture. No text, no letters, no numbers, no labels on the rocks, no screens or devices.

**(f2) Scene: finding a match**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> Scene illustration, square, 1:1 aspect ratio, 1024x1024 pixels. A cartoon sea otter named Otto floats upright in calm water, seen from the front, holding his smooth gray rock up beside his head in his right forepaw to show it to the viewer. His expression is quietly proud and happy: chin slightly raised, gentle closed-mouth smile, both eyes open. Behind the raised rock, a simple flat sunset gold circle (#E8A33D) sits like a halo, the only accent in the image.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream heart-shaped face mask (#F6EDDD) over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws (#4E3522), no claws. The rock is a smooth flattened oval about one and a half times the width of his paw, mid gray (#8A8F93), with a darker lower edge (#6F7478), a small highlight (#B4B8BB) and exactly one thin pale diagonal band (#C9CCCE). Under his left forearm (his own left) a pouch fold holds a second, smaller, darker gray rock (#6F7478).
>
> Water is flat kelp teal (#1F6F6B) across the lower third with one light teal ripple ring (#6FC7BF) around him. Background is plain cream (#F6EDDD).
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, no gradients, no glow, no sparkles, no texture. He is not winking. No text, no letters, no check marks, no symbols.

**(f3) Scene: sharing a rock**

> Use the attached image otto-reference.png as the character reference for Otto and match it exactly: same proportions, face, colours, rock and line style.
>
> Scene illustration, landscape, 3:2 aspect ratio, 1536x1024 pixels. Two cartoon sea otters float upright in calm water, facing each other. On the left is Otto, who holds out a plain smooth gray rock in both forepaws toward the second otter. The second otter, on the right, is slightly smaller with slightly lighter brown fur (#7A5638) and reaches out both forepaws to receive it. Both have calm, friendly expressions with gentle closed-mouth smiles.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream heart-shaped face mask (#F6EDDD) over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. Otto's own rock, a smooth mid gray oval (#8A8F93) with exactly one thin pale diagonal band (#C9CCCE), is tucked in the pouch fold under his left forearm (his own left), half visible. The rock he is handing over is a different rock: a plain smooth mid gray oval (#8A8F93) with a darker lower edge (#6F7478) and no band.
>
> The second otter has the same construction and the same cream face mask, and no rock of its own yet.
>
> Water is flat kelp teal (#1F6F6B) across the lower half with light teal ripple rings (#6FC7BF) around each otter. Background is plain cream (#F6EDDD) with two simple kelp fronds in kelp teal at the far right edge.
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, no gradients, no texture. The rock is passed gently, not thrown. No text, no letters, no symbols.

**(f4) Scene: verification against the ledger**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> Scene illustration, landscape, 3:2 aspect ratio, 1536x1024 pixels. A cartoon sea otter named Otto floats upright in calm water beside a flat, upright stone tablet that rises out of the water on the right. The tablet is a tall rounded rectangle in light gray (#B4B8BB) with a darker gray edge (#6F7478). Its face shows a neat column of five simple oval outlines carved into it, like a record of rocks, with no writing. Otto holds his rock up next to one of the carved ovals with both forepaws, comparing the two, with a focused, careful expression and a closed mouth.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream heart-shaped face mask (#F6EDDD) over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. The rock is a smooth flattened oval, mid gray (#8A8F93), with a darker lower edge (#6F7478), a small highlight (#B4B8BB) and exactly one thin pale diagonal band (#C9CCCE). The carved oval he compares it with has the same diagonal band carved into it. Under his left forearm (his own left) a pouch fold holds a second, smaller, darker gray rock (#6F7478).
>
> Water is flat kelp teal (#1F6F6B) across the lower third with a few light teal wave lines (#6FC7BF). Background is plain cream (#F6EDDD).
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, at most one hard-edged shadow tone per colour, no gradients, no texture. The tablet has no text, no letters, no numbers, no runes and no check marks: only the plain oval outlines.

**(f5) Scene: a raft of otters**

> Use the attached image otto-reference.png as the character reference for the otter in the centre and match it exactly: same proportions, face, colours, rock and line style.
>
> Scene illustration, landscape, 3:2 aspect ratio, 1536x1024 pixels, seen from directly above. Five cartoon sea otters float on their backs side by side in a loose row on calm water, paws linked with their neighbours, each holding a smooth gray rock on its belly. The otter in the centre is Otto. All have calm, content expressions with closed mouths; one at the end is asleep with its eyes drawn as two small downward arcs.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream heart-shaped face mask (#F6EDDD) over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. Otto's rock is a smooth mid gray oval (#8A8F93) with exactly one thin pale diagonal band (#C9CCCE). Under his left forearm (his own left) a pouch fold holds a second, smaller, darker gray rock (#6F7478).
>
> The other four otters share the same construction and cream face mask but vary slightly in size and fur tone (#7A5638 or #5C3F2A). Their rocks are plain gray ovals in tones between #6F7478 and #B4B8BB, with no bands. Each otter has exactly two forepaws, two hind feet and one tail.
>
> Water is flat kelp teal (#1F6F6B) filling the whole image, with light teal ripple rings (#6FC7BF) around the group and three long strands of kelp in dark teal (#12343B) drifting across one corner.
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, no gradients, no texture. No text, no letters, no symbols.

**(f6) Scene: built-ins first**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> Scene illustration, landscape, 3:2 aspect ratio, 1536x1024 pixels. A cartoon sea otter named Otto floats on his back in calm water, seen at a three-quarter angle. He holds his own rock on his belly with his right forepaw. With his other forepaw he lifts the second, smaller rock out of the pouch under his left forearm and looks down at it with a content, satisfied expression and a gentle closed-mouth smile. On the far right, out of his reach and not looked at, a small pile of four other loose rocks sits on a kelp ledge, drawn smaller and paler than the rest of the scene.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each, no eye whites; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32), one darker shadow tone (#4E3522). Cream heart-shaped face mask (#F6EDDD) over cheeks and muzzle with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. His own rock is a smooth flattened oval, mid gray (#8A8F93), with a darker lower edge (#6F7478), a small highlight (#B4B8BB) and exactly one thin pale diagonal band (#C9CCCE). The pouch is a visible curved fold of loose skin under his left forearm (his own left); the rock he lifts from it is smaller, darker gray (#6F7478) and has no band.
>
> The pile of rocks on the ledge is pale gray (#B4B8BB and #C9CCCE) with no bands. Water is flat kelp teal (#1F6F6B) with one light teal ripple ring (#6FC7BF) around him. Background is plain cream (#F6EDDD).
>
> Style: flat vector illustration, one even dark teal outline (#12343B) with rounded ends, flat fills, at most one hard-edged shadow tone per colour, no gradients, no texture. He has exactly two forepaws. No text, no letters, no arrows, no symbols.

**(g1) Empty state: no results**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> A small, simple spot illustration, square, 1:1 aspect ratio, 1024x1024 pixels, designed to be shown at 160 pixels wide, so shapes are bold and details are few. A cartoon sea otter named Otto, seen from the front from the waist up, holds his smooth gray rock against his chest with his left forepaw and looks at his other forepaw, which is held open and empty, palm up. His head is tilted slightly and his expression is mildly puzzled and calm: closed mouth, one short brow line raised. He is not sad or upset.
>
> Otto: large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32). Cream heart-shaped face mask (#F6EDDD) with a small cream bib. Dark brown mitten forepaws (#4E3522), no claws. The rock is a smooth mid gray oval (#8A8F93) with exactly one thin pale diagonal band (#C9CCCE).
>
> Style: flat vector illustration, one even, slightly thicker dark teal outline (#12343B) with rounded ends, flat fills, no shading, no gradients, no texture. Plain white background (#FFFFFF), no water, no scenery. No text, no letters, no question marks, no symbols.

**(g2) Empty state: nothing synced yet**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> A small, simple spot illustration, square, 1:1 aspect ratio, 1024x1024 pixels, designed to be shown at 160 pixels wide, so shapes are bold and details are few. A cartoon sea otter named Otto, seen from the front from the waist up, holds his smooth gray rock in his right forepaw and lifts his left forearm to show the pouch underneath it: a curved fold of loose skin, open and empty. He looks at the viewer with a calm, friendly, expectant expression and a gentle closed-mouth smile.
>
> Otto: large round head slightly wider than tall; small half-circle ears low on the sides; two solid dark teal-black oval eyes (#12343B) with one white highlight dot each; broad rounded triangular dark brown nose (#2E1F15); small closed "w" mouth; three short whiskers each side. Warm brown fur (#6B4A32). Cream heart-shaped face mask (#F6EDDD) with a small cream bib. Dark brown mitten forepaws (#4E3522), no claws. The rock is a smooth mid gray oval (#8A8F93) with exactly one thin pale diagonal band (#C9CCCE). The pouch is under his own left forearm, which is on the viewer's right.
>
> Style: flat vector illustration, one even, slightly thicker dark teal outline (#12343B) with rounded ends, flat fills, no shading, no gradients, no texture. Plain white background (#FFFFFF), no water, no scenery. No text, no letters, no arrows, no symbols.

**(g3) Empty state: idle or offline**

> Use the attached image otto-reference.png as the character reference and match it exactly: same proportions, face, colours, rock and line style.
>
> A small, simple spot illustration, square, 1:1 aspect ratio, 1024x1024 pixels, designed to be shown at 160 pixels wide, so shapes are bold and details are few. A cartoon sea otter named Otto floats on his back, asleep, seen from the side, holding his smooth gray rock on his chest with both forepaws. His eyes are closed, drawn as two small downward arcs, and his mouth is a small closed "w". One strand of kelp is wrapped loosely across his middle.
>
> Otto: stocky rounded build; large round head slightly wider than tall; small half-circle ears low on the side of the head; broad rounded triangular dark brown nose (#2E1F15); three short whiskers. Warm brown fur (#6B4A32). Cream heart-shaped face mask (#F6EDDD) with a small cream bib. Dark brown mitten forepaws and webbed hind feet (#4E3522), no claws. Thick flattened tail. The rock is a smooth mid gray oval (#8A8F93) with exactly one thin pale diagonal band (#C9CCCE). A second, smaller, darker gray rock (#6F7478) shows in the pouch fold under his left forearm.
>
> Under him, one small rounded patch of flat kelp teal water (#1F6F6B) with one light teal ripple line (#6FC7BF). The kelp strand is dark teal (#12343B).
>
> Style: flat vector illustration, one even, slightly thicker dark teal outline (#12343B) with rounded ends, flat fills, no shading, no gradients, no texture. Plain white background (#FFFFFF). No text, no letters, no "Z" letters, no symbols.

### 8.2 Negative list

Append this line to any prompt when a result drifts:

> Do not include: smug, smirking, sly or winking expressions; half-closed eyes; visible teeth or tongue; weapons; rocks being thrown; clams, shells or animals being hit, cracked or eaten; clothing, hats, glasses or jewellery; computers, phones or screens; realistic or photographic rendering; 3D render; fur texture; gradients, glows or drop shadows; extra limbs, extra paws, extra tails or extra fingers; a second band or any letter, symbol or face on the rock; text, letters, numbers, signatures or watermarks anywhere.

Things that must never appear in any Otto image:

- A smug, sly or winking expression
- Weapons, or the rock used as one
- Clams, shells or any animal being smashed, cracked or eaten
- Realistic photo style, 3D rendering or painted fur
- Extra limbs, paws, tails or digits
- Text artifacts: letters, numbers, pseudo-writing, signatures, watermarks
- Otto without his rock
- Clothing, accessories, devices
- Human hands, or human-like posture and gestures
- River otter features: a long thin body, a long thin tail, a narrow head

### 8.3 Alt text

Every Otto image on a web page needs alt text of one sentence that says what he is doing, for example: "Otto the sea otter floats on his back holding a smooth gray rock." Spot illustrations that sit beside a text message that already says the same thing use empty alt text (`alt=""`).

### 8.4 Consistency checklist

Review each generated image against every line. Reject the image if any line fails.

**Character**

- [ ] Sea otter build: stocky, rounded, thick flattened tail. Not a river otter, beaver or seal.
- [ ] Head is round, slightly wider than tall; ears are small half-circles low on the sides.
- [ ] Eyes are solid dark ovals with one highlight each. No eye whites, eyelashes or coloured iris.
- [ ] Cream face mask is a rounded heart shape with a point between the eyes, and a cream bib.
- [ ] Nose is a broad rounded triangle. Mouth is a small closed "w".
- [ ] Three whiskers per side.
- [ ] Exactly two forepaws, two hind feet, one tail. No claws, no separate fingers.
- [ ] Fur is `#6B4A32` with at most one shadow tone. Paws and feet are darker.

**Rock and pouch**

- [ ] The rock is present and held gently.
- [ ] The rock is a smooth gray oval, about 1.5 times the width of a paw.
- [ ] The rock has exactly one thin pale diagonal band, and nothing else on it (sizes of 64 px and above).
- [ ] The pouch fold is under Otto's own left forearm. Check that the image is not mirrored.
- [ ] The pouch rock is smaller, darker, has no band, and is visible in full-body views (unless the scene shows it taken out or the pouch empty).
- [ ] Other otters' rocks have no band.

**Expression and content**

- [ ] Expression is one of the allowed set. Not smug, not winking, no teeth.
- [ ] Nothing is being hit, broken, thrown or eaten.
- [ ] No clothing, accessories, devices or human posture.

**Style**

- [ ] Flat vector look: flat fills, hard-edged shadow shapes only.
- [ ] One even dark teal outline with rounded ends.
- [ ] No gradients, glows, drop shadows, textures or fur strokes.
- [ ] Only palette colours. Sample the fur, mask, rock and water and compare with section 7.3.
- [ ] No text, letters, numbers, pseudo-writing, signature or watermark anywhere.

**Use**

- [ ] The required empty area is empty (banner, hero).
- [ ] Aspect ratio and crop are as requested.
- [ ] The image still reads when scaled to its display size (160 px for spots, 32 px and 16 px for marks).

## 9. Accessibility and dark mode

**Contrast**

- Body text meets WCAG 2.2 AA (4.5:1) on every surface it is allowed on; section 2.4 lists each result.
- Controls, focus rings and meaningful icons meet 3:1 against the surface next to them.
- The ordinary border token is decorative. Do not rely on it to show where a control is.
- Recompute the tables in section 2.4 whenever a token changes.

**Not colour alone**

- Status, activity and kind are always written as words. Icons are a second cue.
- Links in running text are underlined.
- The current navigation item has a bar and a heavier weight, not only a colour.
- Form errors have an icon and a message.

**Keyboard and focus**

- Every interactive element is reachable by keyboard and shows the 2 px focus ring with a 2 px offset.
- The focus ring is Kelp Teal on the light theme and Sunset Gold on the dark theme. On a Kelp Teal button the ring's offset keeps a gap of page background between the button and the ring.
- Scrollable code blocks and tables are focusable.
- A "Skip to content" link comes first on every page.

**Text**

- Sizes are in `rem`. Layouts hold at 200% zoom and at 320 px width without horizontal scrolling, except code blocks and wide tables, which scroll inside their own box.
- Minimum text size is 12 px, used only for pills and table heads at weight 600.
- Line length for prose stays at or below 72 characters.

**Motion**

- `prefers-reduced-motion: reduce` removes all transitions and stops the mascot animation.
- Nothing flashes. No looping animation runs past 5 seconds without a pause control.

**Images**

- Mascot art has alt text (section 8.3). Decorative art has empty alt text.
- No information is carried only by an illustration.

**Dark mode**

- The dark theme follows the system setting by default. A switch in the header sets `data-theme` and stores the choice locally.
- Dark surfaces get lighter as they rise: Ink for the page, Deep Sea for cards, Raised for menus.
- Brand colours shift for dark: links use Water Light, primary buttons use Water Light with Ink text, the accent stays Sunset Gold. Kelp Teal and Otter Brown are not used for text on dark surfaces.
- Status tints are dark, low-saturation versions with light foregrounds. Do not reuse the light theme's tints on dark surfaces.
- Mascot art is not recoloured for dark mode. Illustrations with a Cream background sit in a Cream panel with a 20 px radius. Spot illustrations with a transparent background need a Cream outline or panel, because brown fur has low contrast on Deep Sea.
- Terminal samples are dark in both themes. Code blocks follow the theme.
- Set `color-scheme` on the root so browser controls and scrollbars match.
- Check both themes with forced colours (Windows high contrast): borders and focus rings must remain, so use real `border` and `outline` properties rather than box shadows.

**CLI**

- Colour follows section 2.5 and is off under `NO_COLOR`, non-terminal output, `TERM=dumb` and `--json`.
- Output never depends on colour, emoji or box-drawing characters to be understood.

## 10. Changes from the brand guide

| Item | Brand guide | This document | Reason |
| --- | --- | --- | --- |
| Six brand colours | Proposed | Kept, same hex values | They pass contrast in their stated roles. They should still be re-sampled once the mascot art is final. |
| Page background | Cream for all pages | Cream for marketing; Foam `#FCF8F0` for docs and product pages | Cream is a strong tint behind dense reference text and tables. Foam keeps the warmth and raises every contrast figure. |
| Rock Gray as a border | "The rock, borders, muted UI" | The rock and decorative graphics only | Computed 2.81:1 on Cream and 3.08:1 on Foam. Controls use Pebble `#80878B` (3.06:1 or better on every light surface). Muted text uses Slate `#586B70`. |
| Dark theme | "Deep Sea: dark backgrounds" | Ink `#0C2227` page, Deep Sea surface, Raised `#1A444C` | Three levels are needed to show elevation without shadows. |
| Status, activity and kind colours | Not defined | Twelve foreground and tint pairs per theme | The card schema has these values and the interface needs to show them. |
| Fonts | Fredoka, Inter, JetBrains Mono | Kept; weights, fallbacks and hosting rules added | All three are SIL OFL 1.1 and self-hostable. |
| Shell-cracking pose | Pose 3, "cracking a shell with the rock (success)" | Removed from the image set | Nothing is shown being struck or broken. "Found a match" (holding the rock up) covers success. |
| New poses | Seven poses | Adds comparing with a tablet, searching a row of rocks, built-ins first, the raft | They map to product actions: verification, search, built-in cards, datasets. |
| The rock's detail | "Smooth, rounded, gray" | Adds one pale diagonal band | Gives image models and illustrators a fixed detail that identifies Otto's own rock. |
| Pronoun | "its" | "he/him" | The mascot was named Otto after the brand guide's mascot section was written. |

Two items in other documents need a decision but are not changed here:

- The brand guide's vocabulary table places the word "pouch" in a CLI status line ("3 datasets in your pouch"). AGENTS.md says the otter vocabulary never appears in CLI output. This document follows AGENTS.md.
- The brand guide's "Short name: Otter" sits close to the mascot name Otto and the command `otto`. This document always uses the full product name.

## 11. Open decisions for Brennan

1. **Docs background.** Approve Foam `#FCF8F0` for product pages, or keep Cream everywhere.
2. **Display font.** Confirm Fredoka SemiBold for the wordmark before the logo is drawn. The wordmark is converted to outlines, so changing it later means redrawing the lockups.
3. **Status hues.** Approve the hue per status in section 2.3, in particular green for status `active` versus teal for activity `active`.
4. **The rock's band.** Approve the single pale diagonal band as the detail that marks Otto's rock, or choose another (a notch, a darker spot).
5. **Shell-cracking pose.** Confirm it is removed from the image set, and update the brand guide's pose list and sticker prompt to match.
6. **CLI colour rules in the spec.** Section 2.5 proposes rules the spec does not state yet: when colour is off (`NO_COLOR`, non-terminal, `TERM=dumb`, `--json`), whether to add a `--color auto|always|never` flag, and stripping escape and control characters from card text before printing. These belong in spec sections 8 and 11 if accepted.
7. **Icon set.** Adopt Lucide (ISC licence) as the base icon set, or draw a custom set to the rules in section 4.4.
8. **Logo production.** Who draws the final vector mark and the 16 px and 32 px favicons from the accepted generated references.
9. **Default theme.** Follow the system setting (proposed), or default to light.
10. **Web empty states.** Confirm that spot illustrations of Otto are allowed in web empty states (the brand guide allows them) while docs pages, error pages and the CLI stay without him.
11. **"Pouch" in the CLI status line.** Resolve the difference between the brand guide and AGENTS.md noted in section 10.
12. **Optional terminal theme.** Decide whether to publish the palette in section 2.5 as installable terminal themes, or keep it for website samples only.
13. **Re-sampling.** After the reference sheet is accepted, sample the fur, mask and rock colours from it, update sections 2.1 and 7.3 if they moved, and recompute section 2.4.
