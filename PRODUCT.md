# Fort Hamilton website

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Static HTML and CSS for GitHub Pages. No client script, external fonts, or build step.

## Users

Linux amd64 users, especially Debian server operators, who want to download, verify, and install Fort.

## Product Purpose

Fort edits application secrets locally in a terminal. It stores key-value pairs in SOPS JSON encrypted for age recipients. Editing needs no Podman service.

## Capabilities and Constraints

Offer the current release candidate explicitly as a prerelease. Prioritize the Debian package and provide the portable archive and RPM. Public APT delivery is not live. Keep release verification ahead of installation. Do not publish the local rehearsal's credentials or URLs.

## Brand Commitments

Fort Hamilton. Your secrets. Your machine. The user specified the minimal, functional engineering aesthetic of usgraphics.com, with installation first.

## Evidence on Hand

The README documents the supported installation and verification path. Use the real editor capture in `docs/fort-editor.png` and immutable release assets from `SppamLite/fort-hamilton`.
