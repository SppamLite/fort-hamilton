# Fort Hamilton website

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

GitHub Pages serves static HTML and CSS. An inline script adds a Copy button when the browser supports clipboard access. The instructions work without JavaScript. The site uses local fonts. The [Pages workflow](docs/releases.md#publish-the-installation-homepage) validates and stages the static files before deployment.

## Users

The site helps Linux `amd64` users, especially Debian server operators, download and install Fort.

## Product Purpose

Fort edits application secrets locally in a terminal. It encrypts values in `<name>.fort.json` for one named key pair. Users keep the private key and its backup separate from the project. They can edit offline without Podman and transfer just the encrypted document to a server for interactive launch.

## Capabilities and Constraints

Feature the current stable release. Put Debian 13 `amd64` first. Use one Cloudsmith repository for stable releases. Offer release candidates only as direct GitHub downloads.

Keep the Debian package, portable archive and RPM available without a repository. Show how to compare each download with the release before installation. Link to instructions for creating an encrypted file and launching services. Never publish credentials or URLs from local rehearsals.

## Brand Commitments

Fort Hamilton. Your secrets. Your machine. The user specified the minimal, functional engineering aesthetic of usgraphics.com, with installation first.

## Evidence on Hand

Follow the [installation instructions](README.md#installation) and [website design](DESIGN.md). Use immutable release assets from `SppamLite/fort-hamilton`. For `docs/fort-editor.png`, capture the featured release with dummy entries and masked values.
