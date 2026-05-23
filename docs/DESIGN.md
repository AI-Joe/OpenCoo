---
name: Lullaby & Light
colors:
  surface: '#fff8f5'
  surface-dim: '#e3d8d0'
  surface-bright: '#fff8f5'
  surface-container-lowest: '#ffffff'
  surface-container-low: '#fdf1ea'
  surface-container: '#f8ece4'
  surface-container-high: '#f2e6de'
  surface-container-highest: '#ece0d9'
  on-surface: '#201b16'
  on-surface-variant: '#404945'
  inverse-surface: '#352f2a'
  inverse-on-surface: '#faefe7'
  outline: '#717975'
  outline-variant: '#c0c8c3'
  surface-tint: '#3a6758'
  primary: '#3a6758'
  on-primary: '#ffffff'
  primary-container: '#a7d7c5'
  on-primary-container: '#325f51'
  inverse-primary: '#a1d1bf'
  secondary: '#665781'
  on-secondary: '#ffffff'
  secondary-container: '#dfccfe'
  on-secondary-container: '#63547e'
  tertiary: '#5e5e5b'
  on-tertiary: '#ffffff'
  tertiary-container: '#cecdc8'
  on-tertiary-container: '#575753'
  error: '#ba1a1a'
  on-error: '#ffffff'
  error-container: '#ffdad6'
  on-error-container: '#93000a'
  primary-fixed: '#bcedda'
  primary-fixed-dim: '#a1d1bf'
  on-primary-fixed: '#002118'
  on-primary-fixed-variant: '#214f41'
  secondary-fixed: '#ebdcff'
  secondary-fixed-dim: '#d1beef'
  on-secondary-fixed: '#21143a'
  on-secondary-fixed-variant: '#4e4068'
  tertiary-fixed: '#e4e2dd'
  tertiary-fixed-dim: '#c8c6c2'
  on-tertiary-fixed: '#1b1c19'
  on-tertiary-fixed-variant: '#474744'
  background: '#fff8f5'
  on-background: '#201b16'
  surface-variant: '#ece0d9'
typography:
  headline-lg:
    fontFamily: Plus Jakarta Sans
    fontSize: 32px
    fontWeight: '700'
    lineHeight: 40px
    letterSpacing: -0.02em
  headline-lg-mobile:
    fontFamily: Plus Jakarta Sans
    fontSize: 24px
    fontWeight: '700'
    lineHeight: 32px
  headline-md:
    fontFamily: Plus Jakarta Sans
    fontSize: 24px
    fontWeight: '600'
    lineHeight: 32px
  body-lg:
    fontFamily: Plus Jakarta Sans
    fontSize: 18px
    fontWeight: '400'
    lineHeight: 28px
  body-md:
    fontFamily: Plus Jakarta Sans
    fontSize: 16px
    fontWeight: '400'
    lineHeight: 24px
  label-md:
    fontFamily: Plus Jakarta Sans
    fontSize: 14px
    fontWeight: '600'
    lineHeight: 20px
    letterSpacing: 0.01em
  status-number:
    fontFamily: Plus Jakarta Sans
    fontSize: 48px
    fontWeight: '700'
    lineHeight: 48px
    letterSpacing: -0.04em
rounded:
  sm: 0.25rem
  DEFAULT: 0.5rem
  md: 0.75rem
  lg: 1rem
  xl: 1.5rem
  full: 9999px
spacing:
  unit: 8px
  container-padding-mobile: 1.25rem
  container-padding-desktop: 2.5rem
  gutter: 1rem
  stack-sm: 0.5rem
  stack-md: 1rem
  stack-lg: 2rem
---

## Brand & Style

This design system is anchored in the concept of "reassurance through soft precision." The target audience consists of sleep-deprived parents who require information that is easy to digest at a glance, especially in low-light environments. 

The aesthetic style is a hybrid of **Soft Minimalism** and **Modern Tactility**. It prioritizes heavy whitespace to reduce cognitive load and uses a gentle, organic color palette to evoke a sense of calm and safety. Every interaction should feel intentional and quiet, avoiding jarring transitions or sharp edges that could feel aggressive during late-night monitoring.

## Colors

The palette is designed to be low-stimulation.
- **Primary (Soft Mint):** Used for positive health indicators, active states, and primary actions. It represents growth and vitality.
- **Secondary (Gentle Lavender):** Reserved for sleep-related data, night-mode toggles, and soothing features.
- **Neutrals (Warm Bone & Cocoa):** The background utilizes a warm, off-white (#F9F7F2) instead of pure white to reduce eye strain. Text is rendered in a soft cocoa brown (#6B635D) to maintain high legibility without the harsh contrast of pure black.
- **Status Tokens:** "Normal" utilizes the primary mint. "Alert" uses a soft, desaturated coral to signal urgency without inducing panic.

## Typography

We use **Plus Jakarta Sans** across all levels. Its open counters and friendly, rounded terminals ensure high legibility even when brightness is dimmed on a mobile device.

- **Headlines:** Use a tighter letter-spacing to create a "nested" and friendly feel.
- **Body Text:** Increased line-height (1.5x) is essential for readability for tired eyes.
- **Status Numbers:** A specialized token for large data points (like BPM or Room Temp), ensuring the most critical information is the first thing a parent sees.

## Layout & Spacing

This design system uses a **Fluid-Fixed Hybrid** model. On mobile, content is stacked vertically with a single column. On tablets and desktops, we utilize a 12-column fluid grid that caps at a maximum width of 1440px to prevent data from feeling sparse.

The spacing rhythm is strictly based on an 8px scale. Generous "breathing room" (stack-lg) is used between different monitoring modules (e.g., separating the video feed from the health stats) to prevent the UI from feeling cluttered. Touch targets are a minimum of 48x48px to accommodate clumsy, one-handed use while holding a baby.

## Elevation & Depth

We avoid high-contrast shadows. Instead, we use **Ambient Tints**. Depth is created using:

1.  **Tonal Layering:** The main background is the warmest neutral (#F9F7F2). Surfaces (cards) are pure white (#FFFFFF) to make them subtly "pop."
2.  **Soft Shadows:** Shadows use the secondary lavender or neutral cocoa color in the shadow-mix (e.g., `rgba(107, 99, 93, 0.08)`) with a high blur radius (20px+) and 0px spread. This makes elements feel like they are floating gently on a soft cushion rather than sitting on a hard surface.
3.  **Active Depth:** When a parent interacts with a button, the shadow should decrease, mimicking the physical act of pressing into a soft material.

## Shapes

The shape language is dominated by high-radius curves.
- **Cards/Containers:** Use `rounded-xl` (1.5rem) to create a friendly, safe appearance.
- **Buttons/Inputs:** Use `rounded-lg` (1rem). 
- **Icons:** Should always be enclosed in a circular or "squircle" background to maintain the soft visual theme.
- **Charts:** Line graphs should use "monotone" interpolation (smooth curves) rather than jagged, straight lines.

## Components

- **Monitoring Cards:** These are the primary containers. They feature a white background, `rounded-xl` corners, and a subtle ambient shadow. Any status icons (heart rate, movement) should be placed in the top-right corner.
- **Status Chips:** Small, pill-shaped indicators. "Normal" states use a light mint background with dark mint text. "Alert" states should pulse gently with a soft coral glow.
- **Action Buttons:** Primary buttons use the Mint color with white text. Secondary buttons are ghost-style with a Lavender border.
- **Input Fields:** Use a subtle warm-grey border that thickens slightly on focus. Avoid harsh black outlines.
- **Sleep Toggles:** Use a "Switch" component that is oversized and easy to hit. When active (Sleep Mode), the track should turn Gentle Lavender.
- **Health Indicators:** Large display components for Vitals. The number is the hero (using `status-number` typography), paired with a small, descriptive label below.