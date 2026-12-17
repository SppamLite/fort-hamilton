---
name: Fort Hamilton
description: Installation sheet for Linux amd64.
colors:
  paper: "#f9f9f6"
  ink: "#181916"
  muted: "#555752"
  rule: "#c1c3bb"
  signal: "#ff601b"
  wash: "#eaece5"
  selection: "#ffb28e"
typography:
  section:
    fontFamily: '"SFMono-Regular", Consolas, "Liberation Mono", monospace'
    fontSize: "1.25rem"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.03em"
  body:
    fontFamily: '"SFMono-Regular", Consolas, "Liberation Mono", monospace'
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.48
  label:
    fontFamily: '"SFMono-Regular", Consolas, "Liberation Mono", monospace'
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.48
spacing:
  row-inset: "0.8rem"
  column-gap: "1rem"
  mobile-inset: "1.25rem"
components:
  project-nav: {typography: "{typography.label}", textColor: "{colors.ink}"}
  release-status: {typography: "{typography.label}", textColor: "{colors.ink}"}
  download-row: {padding: "0.8rem 0", textColor: "{colors.ink}"}
  verification: {padding: "0.8rem 0", textColor: "{colors.ink}"}
  guide-row: {typography: "{typography.body}", padding: "0.8rem 0"}
  command-block: {typography: "{typography.label}", backgroundColor: "{colors.wash}", padding: "1rem"}
---

# Design System: Fort Hamilton

## Overview
**Creative North Star: "The Installation Sheet"**

The US Graphics brief puts installation first. The FH masthead leads to a short introduction and the files.

Verification opens in place before the editor capture and guides.

**Key Characteristics:**
- Debian first, with architectures aligned.
- One mono face and square edges.

## Colors
**The Signal Rule.** Orange marks the candidate square, hovered underlines and pressed rows.

Ink on paper. Muted notes and architecture labels, fine rule dividers, wash for hover and commands, peach for selection.

## Typography
Local mono with tabular figures. Bold section type for motto and headings, bold body for packages, labels for metadata. Verification prose uses 0.9375rem.

**The Filename Rule.** At 56rem and below, move filenames under the package, architecture and arrow.

## Layout
Center 66rem including 2rem side padding. A 25% rail precedes a 3% gap. At 44rem and below, stack with a 1.1rem gap. Filenames drop to 0.8125rem here, status at 56rem.

## Elevation & Depth
No shadows. Ink rules frame the sheet (4px) and divide sections (1px).

## Components
- **Navigation:** Underlined links move below the FH mark on mobile.
- **Downloads and guides:** Full-row links end in download or external arrows.
- **Verification:** Native disclosure with a plus that becomes a minus.

Rows and summaries use wash on hover and signal on press. Focus uses a 2px ink outline offset by 3px.

## Do's and Don'ts
### Do:
- **Do** show verification before installation and link the real editor capture to full size.

### Don't:
- **Don't** truncate filenames or rely on color alone for status.
