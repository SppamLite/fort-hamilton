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
  column-gap: "3%"
  mobile-inset: "1.25rem"
components:
  project-nav: {typography: "{typography.label}", textColor: "{colors.ink}"}
  release-status: {typography: "{typography.label}", textColor: "{colors.ink}"}
  download-row: {padding: "0.8rem 0", textColor: "{colors.ink}"}
  verification: {padding: "0.8rem 0", textColor: "{colors.ink}"}
  guide-row: {typography: "{typography.body}", padding: "0.8rem 0"}
  command-block: {typography: "{typography.label}", backgroundColor: "{colors.wash}", padding: "1rem"}
  copy-command: {typography: "{typography.label}", backgroundColor: "{colors.wash}", padding: "0.75rem"}
---

# Design System: Fort Hamilton

## Overview

The [homepage](docs/index.html) puts installation first. Follow the FH header with a short introduction and the Debian instructions. Show users how to compare a download with the release before they install it. Put the editor screenshot and guides after the downloads. Link the screenshot to the full-size image.

## Colors

Use ink on paper, with muted notes and architecture labels. Use the orange signal color for the release square, link underlines on hover and rows on press. Always name the release status in text. Use wash for command blocks and hovered rows, and peach for selected text.

## Typography

Use one local monospace font with tabular figures. Use bold section type for the motto and headings, bold body type for package names and label type for metadata. Set the text inside expandable instructions to 0.9375rem.

## Layout

Center the page at a maximum width of 66rem, including 2rem of padding on each side. Give the left column 25% of the width and leave a 3% gap. Align the architecture labels. Never truncate filenames.

| Viewport width | Layout changes in [fort.css](docs/fort.css) |
| --- | --- |
| 56rem or less | Move filenames below the package, architecture and arrow. Set the status text to 0.8125rem. |
| 44rem or less | Stack the columns with a 1.1rem gap. Use 1.25rem page padding and 0.8125rem filenames. Move navigation links below the FH mark. |

## Elevation & Depth

Keep edges square. Use 4px ink lines to frame the page and 1px lines to divide sections. Do not use shadows.

## Components

Underline navigation links. Make each download or guide row a link that ends in a download or external arrow. Use native expandable sections for instructions. Change the plus to a minus when the section opens. For keyboard focus, use a 2px ink outline with a 3px offset.
