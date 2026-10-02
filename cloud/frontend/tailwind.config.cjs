/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      fontFamily: {
        // Archivo carries headings and UI chrome; Source Serif 4 carries prose;
        // IBM Plex Mono carries dates, values, and data labels.
        display: ['Archivo', 'ui-sans-serif', 'system-ui', 'sans-serif'],
        serif: ['"Source Serif 4"', 'Georgia', 'Cambria', 'serif'],
        mono: ['"IBM Plex Mono"', 'ui-monospace', 'SFMono-Regular', 'Menlo', 'monospace'],
      },
      colors: {
        border: 'hsl(var(--border))',
        input: 'hsl(var(--input))',
        ring: 'hsl(var(--ring))',
        background: 'hsl(var(--background))',
        foreground: 'hsl(var(--foreground))',
        primary: {
          DEFAULT: 'hsl(var(--primary))',
          foreground: 'hsl(var(--primary-foreground))',
        },
        secondary: {
          DEFAULT: 'hsl(var(--secondary))',
          foreground: 'hsl(var(--secondary-foreground))',
        },
        destructive: {
          DEFAULT: 'hsl(var(--destructive))',
          foreground: 'hsl(var(--destructive-foreground))',
        },
        muted: {
          DEFAULT: 'hsl(var(--muted))',
          foreground: 'hsl(var(--muted-foreground))',
        },
        accent: {
          DEFAULT: 'hsl(var(--accent))',
          foreground: 'hsl(var(--accent-foreground))',
        },
        card: {
          DEFAULT: 'hsl(var(--card))',
          foreground: 'hsl(var(--card-foreground))',
        },

        // ── Stratum control-panel palette (dark) ───────────────────────────
        // Tokens are named by ROLE, not by material, because the source palette
        // inverts on a dark ground: ink #0F1A20 becomes the page, cool paper
        // #EDF0F1 becomes the type.
        //
        // The three signal hues each carry two stops. The base is the brand hex
        // and is used for fills, dots, and borders. The `-bright` stop exists
        // because the brand hexes were picked against paper and land at
        // 3.0–4.2:1 on this ground — too low for text — so anything that has to
        // be *read* uses `-bright` (all ≥ 5:1). Contrast ratios below are
        // against bg #0F1A20.
        //
        // Namespaced under `st` so it sits alongside the existing dark app
        // shell, and so it cannot collide with Tailwind's built-in
        // amber/emerald/green scales that the signed-in pages still use.
        st: {
          bg: '#0F1A20', // ink — page ground
          surface: '#16242B', // cards, panels
          'surface-2': '#1C2E36', // inputs, nested wells
          sunken: '#0A1318', // panel headers, recessed strips
          line: '#22343C', // hairline rules
          'line-strong': '#2E444E',

          text: '#EDF0F1', // cool paper — 15.6:1
          'text-muted': '#9FAEB5', // 7.8:1
          'text-faint': '#7A8C94', // 5.1:1

          teal: '#0B6E7F', // deep teal — structure: fills, borders, linework
          'teal-bright': '#38A7BC', // teal that has to be read — 6.3:1
          'teal-wash': '#102D35', // tinted surface

          amber: '#C2610F', // burnt amber — the accent, used sparingly
          'amber-bright': '#E68A2B', // CTA fill (carries ink text at 6.8:1)
          'amber-wash': '#2A1A0B',

          green: '#3F7D4E', // muted green — healthy
          'green-bright': '#5FA971', // 6.3:1
          'green-wash': '#132A19',

          red: '#C0442F', // fault
          'red-bright': '#E5705A', // 5.2:1
          'red-wash': '#2A1512',
        },
      },
      borderRadius: {
        lg: 'var(--radius)',
        md: 'calc(var(--radius) - 2px)',
        sm: 'calc(var(--radius) - 4px)',
      },
    },
  },
  plugins: [],
}
