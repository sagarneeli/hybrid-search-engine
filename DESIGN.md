---
name: Hybrid Search Engine
description: The index at the back of a good reference book, made interactive.
colors:
  cloth: "#123a4f"
  cloth-deep: "#0c2c3d"
  cloth-ink: "#eef6f8"
  cloth-soft: "#b4cdd8"
  marker: "#e3f35f"
  marker-ink: "#14212b"
  keyword: "#1257a8"
  meaning: "#97286f"
  link: "#0d4f78"
  paper: "#eff3f5"
  sheet: "#fbfdfd"
  chosen: "#e1ecf1"
  ink: "#14212b"
  soft: "#4a5b67"
  line: "#c4d1d8"
  leader: "#8ea3af"
  edge: "#7d909c"
  action: "#123a4f"
  action-ink: "#eef6f8"
  action-hover: "#0c2c3d"
  cloth-dark: "#0f3041"
  cloth-deep-dark: "#0a2230"
  cloth-ink-dark: "#e9f2f5"
  cloth-soft-dark: "#a3bfcb"
  marker-dark: "#cfe04a"
  marker-ink-dark: "#10180a"
  keyword-dark: "#4f94e8"
  meaning-dark: "#d9609f"
  link-dark: "#9ccbe8"
  paper-dark: "#0c141a"
  sheet-dark: "#121d25"
  chosen-dark: "#182a35"
  ink-dark: "#e2eaef"
  soft-dark: "#9fb1bc"
  line-dark: "#2b3c47"
  leader-dark: "#5d7280"
  edge-dark: "#647a88"
  action-dark: "#cfe3ec"
  action-ink-dark: "#0c2230"
  action-hover-dark: "#e6f1f6"
typography:
  display:
    fontFamily: "STIX Two Text Variable, STIX Two Text, Georgia, serif"
    fontSize: "clamp(2rem, 4.6vw, 3.5rem)"
    fontWeight: 500
    lineHeight: 1.08
    letterSpacing: "-0.015em"
  headline:
    fontFamily: "STIX Two Text Variable, STIX Two Text, Georgia, serif"
    fontSize: "clamp(1.75rem, 3.4vw, 2.5rem)"
    fontWeight: 500
    lineHeight: 1.15
    letterSpacing: "-0.01em"
  index-letter:
    fontFamily: "STIX Two Text Variable, STIX Two Text, Georgia, serif"
    fontSize: "1.75rem"
    fontWeight: 600
    lineHeight: 1.2
  title:
    fontFamily: "STIX Two Text Variable, STIX Two Text, Georgia, serif"
    fontSize: "1.25rem"
    fontWeight: 600
    lineHeight: 1.3
  index-entry:
    fontFamily: "STIX Two Text Variable, STIX Two Text, Georgia, serif"
    fontSize: "1.125rem"
    fontWeight: 400
    lineHeight: 1.3
  answer:
    fontFamily: "STIX Two Text Variable, STIX Two Text, Georgia, serif"
    fontSize: "1.1875rem"
    fontWeight: 400
    lineHeight: 1.55
  body:
    fontFamily: "Libre Franklin Variable, Libre Franklin, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.55
  control:
    fontFamily: "Libre Franklin Variable, Libre Franklin, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.55
  label:
    fontFamily: "Libre Franklin Variable, Libre Franklin, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.55
  code:
    fontFamily: "Source Code Pro Variable, Source Code Pro, ui-monospace, monospace"
    fontSize: "0.9em"
    fontWeight: 400
rounded:
  xs: "2px"
  sm: "10px"
  md: "13px"
  lg: "16px"
spacing:
  xs: "0.5rem"
  sm: "0.75rem"
  md: "1rem"
  gutter: "1.25rem"
  lg: "1.5rem"
  xl: "3rem"
  column: "3.5rem"
components:
  search-field:
    backgroundColor: "{colors.sheet}"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
  search-button:
    backgroundColor: "{colors.marker}"
    textColor: "{colors.marker-ink}"
    rounded: "{rounded.sm}"
    padding: "0 1.25rem"
  mode-option:
    backgroundColor: "{colors.cloth-deep}"
    textColor: "{colors.cloth-soft}"
    typography: "{typography.control}"
    padding: "0.5rem 0.95rem"
  mode-option-hover:
    backgroundColor: "{colors.cloth-deep}"
    textColor: "{colors.cloth-ink}"
  mode-option-selected:
    backgroundColor: "{colors.cloth-ink}"
    textColor: "{colors.cloth-deep}"
  nav-link:
    textColor: "{colors.cloth-soft}"
    typography: "{typography.control}"
    rounded: "{rounded.sm}"
    padding: "0.6rem 0.75rem"
  nav-link-hover:
    backgroundColor: "{colors.cloth-deep}"
    textColor: "{colors.cloth-ink}"
  button-primary:
    backgroundColor: "{colors.action}"
    textColor: "{colors.action-ink}"
    rounded: "{rounded.md}"
    padding: "0.7rem 1.25rem"
  button-primary-hover:
    backgroundColor: "{colors.action-hover}"
  button-plain:
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    padding: "0.7rem 1.25rem"
  button-plain-hover:
    backgroundColor: "{colors.chosen}"
  panel:
    backgroundColor: "{colors.sheet}"
    rounded: "{rounded.lg}"
    padding: "1.35rem"
  rank-button-selected:
    backgroundColor: "{colors.chosen}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "0.25rem 0.65rem"
  citation:
    backgroundColor: "{colors.chosen}"
    textColor: "{colors.link}"
    rounded: "{rounded.sm}"
    size: "1.5rem"
  citation-hover:
    backgroundColor: "{colors.marker}"
    textColor: "{colors.marker-ink}"
---

# Design System: Hybrid Search Engine

## Overview

**Creative North Star: "The Index at the Back of the Book"**

The site looks and works like the index of a good reference book. A petrol cloth cover holds the title and the search controls. Below it, cool paper carries serif entries, and dotted leaders join each name to its site or its ranks. One yellow highlighter marks what matters.

The look is flat, quiet and fairly dense. Hairlines, tone and alignment do the organizing. Color carries information: keyword search is solid blue and meaning search is striped plum, on every page. The numbers behind a ranking are set out like a worked sum, with a rule above the total.

Light and dark are two versions of the same book. The dark theme turns the paper blue-black and keeps the cover, the highlighter and the two method colors in the same roles.

**Key Characteristics:**
- A full-width cloth cover above a plain paper page.
- Serif for names and headings, sans for reading and controls, mono for code.
- Dotted leaders between a name and its value.
- One highlighter yellow.
- Solid blue for keyword and striped plum for meaning.
- Flat surfaces with thin borders and soft corners.

## Colors

Cool petrol, paper and ink, with one bright highlighter and two colors reserved for data. Values are in the frontmatter. Each color has a light value and a partner ending in `-dark`. Component entries name the light value, and the dark theme swaps in the partner.

### Primary
- **Petrol Cloth** (`cloth`): the cover on every page.
- **Deep Cloth** (`cloth-deep`): the search mode tray and the site menu, and hover on navigation links.
- **Action** (`action`, `action-ink`, `action-hover`): the main button on paper. It is petrol in the light theme and pale in the dark theme, so it stands out in both.
- **Cloth Ink** and **Faded Cloth Ink** (`cloth-ink`, `cloth-soft`): main and secondary text on cloth. The faded ink also edges the site menu on hover.

### Secondary
- **Highlighter** (`marker`, with `marker-ink` for text on it): the search button, the line under the current page, matched words, key sentences, text selection and the focus ring on cloth. Index entries and citations turn yellow on hover.

### Tertiary
- **Keyword Blue** (`keyword`): solid swatches and bars for keyword search. It also draws the text cursor and the focus ring on paper.
- **Meaning Plum** (`meaning`): striped swatches and bars for meaning search, with a solid outline in the same color.

### Neutral
- **Cool Paper** (`paper`): the page.
- **Clean Sheet** (`sheet`): panels, fields, code blocks and the crawl map.
- **Chosen Tint** (`chosen`): the selected result's rank button, citations at rest, and hover on plain buttons.
- **Ink** and **Soft Ink** (`ink`, `soft`): main text, and notes or labels.
- **Index Blue** (`link`): links, result titles, index letters and the dots on the crawl map.
- **Hairline** (`line`): panel borders and the rules between entries.
- **Leader Gray** (`leader`): dotted leaders and the rule above a total. Too faint to mark the edge of a control.
- **Edge Gray** (`edge`): the border of plain buttons and of the chosen rank button.

### Named Rules
**The One Highlighter Rule.** Yellow is the only bright accent. It marks a match, the current page, the search action, or the thing being pointed at. It is never decoration.

**The Solid and Striped Rule.** Keyword is solid blue and meaning is striped plum, always beside a written label. The pattern and the label must be enough without the color.

**The Two Themes Rule.** Every color has a light and a dark value. A new color needs both, and text must meet WCAG AA in both.

## Typography

**Display Font:** STIX Two Text (with Georgia)
**Body Font:** Libre Franklin (with the system sans)
**Label/Mono Font:** Libre Franklin for labels, Source Code Pro for code

**Character:** A bookish serif names things. A clear sans explains them. The fonts are variable and served with the site.

### Hierarchy
- **Display** (500, fluid from 2rem to 3.5rem, 1.08): the opening line on the cover, at most 27 characters wide.
- **Headline** (500, fluid from 1.75rem to 2.5rem, 1.15): the heading of the Crawl and quality pages.
- **Index letter** (600, 1.75rem, 1.2): the letters that divide the index.
- **Title** (600, 1.25rem, 1.3): result titles, section headings, table captions and the site name.
- **Index entry** (400, 1.125rem, 1.3): entries in the index.
- **Answer** (400, 1.1875rem, 1.55): the written answer, in serif so that it reads as a passage.
- **Body** (400, 1rem, 1.55): passages and explanations. Introductory text stops at 65 characters, and results at 46rem.
- **Control** (0.9375rem): navigation, search modes and the site menu. The selected item is 600.
- **Label** (0.875rem): site names, licenses, ranks and notes.
- **Code** (0.9em): code inside passages and answers, sized to the text around it.

### Named Rules
**The Names in Serif Rule.** Titles, entries and headings are serif. Controls, labels and explanations are sans.

**The Lined-Up Numbers Rule.** Ranks, scores and counts use tabular figures. In sums and tables they align at the end of the row.

## Layout

Content sits in one centered column up to 76rem wide, with a 1.25rem gutter. The cover's color runs the full width, while its content keeps to the same column. Text starts at the left edge of that column. The footer is centered on wide screens and starts at the left on phones.

- **Index:** up to three columns, each at least 20rem wide, with 3.5rem between them. A letter stays with its entries.
- **Results:** from 1100px, results take up to 46rem and the explanation takes 18rem to 24rem at the right. The explanation stays in view while results scroll. Below 1100px it opens inside the result.
- **Crawl:** from 1100px, the workers sit in a 22rem column beside the map and the list. Once the crawl ends, the map comes first at full width and the list splits into two columns.
- **Scores:** two columns from 700px.
- **Phones, up to 640px:** navigation moves to its own row, and the search field, modes and site menu stack. The search button shows only its icon, and its name stays available to screen readers. Result titles take a full line, and their ranks move below without a leader.

Spacing is tight inside an item and wider between groups: 0.5rem to 1rem within, 1.5rem between blocks, 3rem or more between columns and major sections.

## Elevation & Depth

The system is flat and uses no shadows to raise anything. Depth comes from tone: cloth, then paper, then the lighter sheet with a thin border. In the dark theme the sheet is also lighter than the paper. The label on the crawl map floats by swapping ink and paper.

### Named Rules
**The Flat Page Rule.** Separate surfaces with tone and a 1px border, never with a drop shadow. Only an open menu casts one, because it floats above the page for a moment.

## Shapes

Corners are soft: 14px to 18px for panels and open menus, 12px to 14px for fields and main buttons, about 10px for controls inside them, and 2px for swatches and highlights. Bars are square where they start and rounded (3px) where they end. Borders are 1px.

The recurring shape is the dotted leader, a row of small round dots on a 7px step, sitting at the text baseline. The lines between pages on the crawl map use the same color and a similar dotted stroke.

## Components

### Buttons
- **Shape:** 10px to 12px corners. A press shrinks the button slightly.
- **Search:** highlighter yellow with dark text, set 5px inside the search field. It darkens slightly on hover.
- **Primary:** petrol cloth with light text on paper, and pale cloth ink with dark text in the dark theme, 600 weight, no border. Used for the main action on paper, such as starting a crawl.
- **Plain:** ink text with a mid-gray edge, and the chosen tint on hover. Used for the second choice beside a primary button.
- **Text:** index blue and underlined. The underline thickens on hover.
- **Focus:** a 3px ring, keyword blue on paper and highlighter yellow on cloth.
- **Working:** the label says what is happening, such as "Starting…".

### Cards / Containers
- **Corner Style:** 14px to 18px.
- **Background:** the lighter sheet, with a hairline border and no shadow.
- **Internal Padding:** 1rem to 1.25rem.
- **Use:** answers, notices and the ranking explanation. Results are not cards. They sit on the page with a hairline between them.

### Inputs / Fields
- **Search field:** a lighter sheet on cloth with no border. The whole field, button included, gets the yellow focus ring.
- **Search modes:** three options in a deep cloth tray with 13px corners. The selected one fills with cloth ink and turns bold.
- **Menus:** real select elements with a drawn arrow. On cloth they sit in deep cloth. In the crawl setup they are borderless rows of one panel, and take the chosen tint on hover. An open menu is a floating sheet with 16px corners, 2.5rem rows and a check mark. Browsers that cannot style an open menu show their own.

### Navigation
The site name is at the left in serif. Links are faded cloth ink, with a deep cloth background on hover. The current page is bold with a 3px yellow underline. A moon or sun button switches the theme, and the choice is remembered.

### Index Entry
A serif name, a dotted leader and a value in soft sans. The index, the crawl setup and the list of pages read share this pattern. In the index, hovering highlights the name in yellow.

### Result
The title and its ranks share a line, joined by a leader. The site, the section and the matching passage follow, with the license at the bottom right. Matched words get a translucent highlight, and a key sentence gets a full one. The ranks are a button that opens the explanation. When chosen on a wide screen, the button gets a tint and a border.

### Ranking Explanation
One block for each method: swatch, name and rank, a sentence of explanation, then bars with their values. A rule above the last row marks the total. Bars are drawn to scale within their block.

### Citation
A small numbered button (1.5rem) inside an answer. It turns yellow on hover and moves the reader to the matching result.

### Crawl Map
Dots on a sheet, joined by dotted lines and named by site in serif. Starting pages are larger. The list beside or below it gives the same pages in words.

### Motion
Motion only explains a change. The chevron turns in 0.2s, a small bar fills for as long as a worker waits, and the map settles as pages arrive. With reduced motion, all of it stops and the map is drawn already settled.

## Do's and Don'ts

### Do:
- **Do** join a name to its value with a dotted leader when they share a line in a list.
- **Do** show keyword as solid blue and meaning as striped plum, with the word beside the swatch or bar.
- **Do** keep the highlighter for matches, the current page, the search action and pointing.
- **Do** set ranks and scores in tabular figures, and put a rule above a total.
- **Do** give every new color a light and a dark value.
- **Do** keep visible focus rings: yellow on cloth, blue on paper.
- **Do** give every drawing, such as the crawl map, an equivalent in words.

### Don't:
- **Don't** use drop shadows to lift panels or buttons. Open menus are the one exception.
- **Don't** use yellow for text on paper. Put dark text on yellow instead.
- **Don't** use the striped pattern for anything except meaning search.
- **Don't** rely on color alone to tell two methods apart.
- **Don't** put each search result in its own card.
