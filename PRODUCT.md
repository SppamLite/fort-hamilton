# Fort Hamilton website

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Static HTML and CSS for GitHub Pages. No client script, external fonts, or build step.

## Users

Linux amd64 users, especially Debian server operators, who want to download, verify, and install Fort.

## Product Purpose

Fort edits application secrets locally in a terminal. It encrypts values in `<name>.fort.json` for one named key pair. Users keep the private key and its backup separate from the project. They can edit offline without Podman and transfer just the encrypted document to a server for interactive launch.

## Capabilities and Constraints

Feature the current native-encryption prerelease, not the retired SOPS build. Make the format break clear before installation: users must recreate their environments, not rename old files. Prioritize the Debian package and provide the portable archive and RPM. Link to the Cloudsmith testing channel for Debian 13 amd64. Keep direct GitHub downloads available without adding a repository. Keep release verification ahead of installation. Do not publish the local rehearsal's credentials or URLs.

## Brand Commitments

Fort Hamilton. Your secrets. Your machine. The user specified the minimal, functional engineering aesthetic of usgraphics.com, with installation first.

## Evidence on Hand

The README documents the supported installation and verification path. Use immutable release assets from `SppamLite/fort-hamilton`. Label the earlier editor capture in `docs/fort-editor.png` until a capture of the native build replaces it.
