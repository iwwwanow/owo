# Styling and customization

Each folder can have its own `.meta/index.css`, loaded only for that folder's page. Use it for page-specific styles; global styles live in the [`iwwwanow/uiu`](https://github.com/iwwwanow/uiu) design system included as `web/static/uiu/owo.css` and imported by `/assets/css/index.css`, which additionally carries owo-owned git repository styles (the `web/static/uiu` submodule itself is unchanged).

```text
uploads/
└── my-portfolio/
    ├── .meta/
    │   ├── index.css   # styles for this page
    │   ├── index.md    # page text (Markdown)
    │   ├── index.html  # custom HTML (shown in an iframe)
    │   └── cover.jpg   # card cover
    └── project1/
        └── ...
```

Styles are not inherited between pages; add `.meta/index.css` to every directory you want to customize.

## Design tokens

owo defines global CSS variables that a page stylesheet can override:

```css
:root {
  /* Colors */
  --WHITE: #fff;
  --LIGHT: #e0e0e0;    /* code blocks, light elements, borders */
  --MEDIUM: #a4a4a4;   /* medium gray */
  --DARK: #535353;     /* card text, code text, hover borders */
  --BLACK: #000;

  --RED: #f00;
  --GREEN: #00ff9b;
  --BLUE: #009bff;     /* links */
  --BLUE-DARK: #0040ff;
  --ORANGE: #ff9b00;

  --js: #f0db4f;
  --css: #2965f1;

  /* Grid and layout */
  --GRID-GAP: 16px;    /* gap between cards */
  --CARD-HEIGHT: 288px;
}
```

`--GRID-GAP` is derived into `--2-GRID-GAP`, `--GRID-GAP-2`, `--GRID-GAP-4` and `--GRID-GAP-8` (`calc` multiples/divisions). The global stylesheet uses Roboto Condensed and Roboto imported from Google Fonts.

## Examples

### Page background

```css
body {
  background-color: #1a1a2e;
}
```

```css
body {
  background: linear-gradient(135deg, #1a1a2e 0%, #16213e 100%);
}
```

```css
body {
  background-image: url('https://example.com/texture.jpg');
  background-size: cover;
  background-attachment: fixed;
}
```

### Fonts with Google Fonts

```css
@import url('https://fonts.googleapis.com/css2?family=Playfair+Display:wght@400;700&display=swap');

* {
  font-family: 'Playfair Display', serif;
}
```

Put `@import` rules at the top of `.meta/index.css`, before any other rules. Popular choices:

- `'Inter', sans-serif` — neutral and modern
- `'Playfair Display', serif` — elegant, for art/design portfolios
- `'Space Mono', monospace` — technical, for developers
- `'Unbounded', sans-serif` — bold, expressive
- `'Cormorant Garamond', serif` — refined, minimal

### Text and link colors

```css
body {
  color: #f0f0f0;
}

h1, h2, h3 {
  color: #ffffff;
}

:root {
  --BLUE: #ff6b6b; /* link color */
}
```

### Cards (`.card__wrapper`)

```css
.card__wrapper {
  background-color: #1e1e2e;
  border-color: #313244;
  color: #cdd6f4;
}

.card__wrapper {
  transition: transform 0.2s ease, box-shadow 0.2s ease;
}
.card__wrapper:hover {
  transform: translateY(-4px);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.3);
}

.card__wrapper {
  border-radius: 12px;
  overflow: hidden;
}
```

### Site header (`.header`)

```css
.header {
  background-color: rgba(0, 0, 0, 0.8);
  backdrop-filter: blur(10px);
  padding: 16px;
  border-bottom: 1px solid #333;
}

.header h5 {
  color: #ffffff;
}
```

### Heading sizes

```css
h1 { font-size: 8em; color: #fff; }
h2 { font-size: 3.2em; color: #ccc; }
h3 { color: #aaa; }
```

### Gap between cards

```css
:root {
  --GRID-GAP: 24px;
}
```

## Dark theme example

```css
/* .meta/index.css */

body {
  background-color: #0d0d0d;
  color: #e0e0e0;
}

:root {
  --LIGHT: #1a1a1a;
  --DARK: #e0e0e0;
  --BLUE: #64b5f6;
}

.card__wrapper {
  background-color: #1a1a1a;
  border-color: #2a2a2a;
  color: #e0e0e0;
  transition: transform 0.15s ease;
}

.card__wrapper:hover {
  transform: translateY(-3px);
}

.header {
  border-bottom: 1px solid #2a2a2a;
}
```

## HTML classes

Use these hooks for targeted styling:

| Selector | What it is |
|---|---|
| `body` | Page background |
| `.wrapper` | Central container (padding, flex column) |
| `.header` | Header with the site title |
| `.grid` | Card grid container (8 columns on desktop, responsive) |
| `.card__wrapper` | One card |
| `.card__cover-container` | Card cover wrapper |
| `.card__img` | Card cover image |
| `.card__text-container` | Card caption overlay |
| `.card__text-header` | Card title |
| `.card__dir-badge` | Directory or text-file badge |
| `.card--git` | Card of a declared git repository |
| `.card__git-badge` | Inverted `git` badge (white on black) replacing the normal card badge |
| `.card__git-error` | Fixed `git pull failed` text on a failed git card/page |
| `.git-banner` | Banner on a git repository page (`body.git-repository`) |
| `.card--span-2` / `.card--span-4` | Expanded card spanning columns |
| `.grid--hidden` | Compact bottom group (demoted and hidden items) |
| `.grid__right-content` | Main content area on a page |
| `.hr_fieldset` | Section separator with label |
| `.border` / `.border_light` / `.border_dashed` | Border modifiers |
| `.footer` | Footer block |

## Other `.meta/` files

- **`index.md`** — page text in Markdown, rendered to HTML.
- **`index.html`** — arbitrary HTML, displayed in an iframe above page content.
- **`index.js`** — JavaScript for animations and interactivity; card links can be selected as `a[href$=".mp4"]`, `a[href$=".png"]`, etc. Append `?static` to the href to get the raw file URL.
- **`cover.jpg`** / **`cover.png`** / **`cover.webp`** — cover shown on the card in the parent folder.
- **`header.md`/`header.html`** and **`footer.md`/`footer.html`** — optional header/footer content; enabled globally with `header.extend-content` / `footer.extend-content`.

See [Content and `.meta`](./content.md) for the full behavior.

## FAQ

**Styles applied, but the font does not load** — make sure `@import` is the first rule in `.meta/index.css`, before any other styles.

**I want different styles on different pages** — each folder has its own `.meta/index.css`; styles do not inherit.

**How to add a fade-in animation**

```css
@keyframes fadeIn {
  from { opacity: 0; transform: translateY(8px); }
  to   { opacity: 1; transform: translateY(0); }
}

.card__wrapper {
  animation: fadeIn 0.3s ease forwards;
}
```
