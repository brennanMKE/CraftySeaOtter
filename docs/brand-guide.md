# Crafty Sea Otter brand guide

Dec 20, 2026 · @Brennan

## Overview

Crafty Sea Otter is a registry of reusable software components that AI coding agents check before writing new code. Agents sync cards for the packages they might use, find a proven building block by intent, and integrate it instead of generating their own.

- **Full name:** Crafty Sea Otter
- **Short name:** Otter (in conversation and docs once the full name has been introduced)
- **Primary domain:** craftyseaotter.com
- **Category:** a registry for agents, in the spirit of a model hub, but for software packages

The name is deliberately whimsical rather than descriptive. The mascot and the story carry the meaning.

## The story

A sea otter keeps a favorite rock in a loose pouch of skin under its forearm and uses it again and again to crack open shells. It doesn’t make a new tool for every meal. It finds a good one, keeps it close, and reuses it.

That is the product in one image:

- **The rock** is a proven software component.
- **The pouch** is the agent’s local dataset of cards, synced and ready offline.
- **Cracking the shell** is the task at hand, solved with a tool that already works.
- **The raft** (a group of sea otters floating together) is the community that shares and maintains the components.

“Crafty” means clever and handy, with a maker’s spirit. On a sea otter it reads as cute and resourceful, not sneaky.

## Positioning and taglines

Positioning: Crafty Sea Otter helps AI agents reuse proven software instead of regenerating it, so builds are faster, more reliable and easier to maintain.

**Audiences**

- Developers who build with coding agents and want them to stop reinventing auth, storage and notifications
- Package maintainers who want agents to find and use their work correctly
- Companies that want a private dataset of their internal packages for their own developers

**Tagline candidates**

| Tagline | Use |
| --- | --- |
| Keep a good rock. | Primary; short and story-led |
| Don’t reinvent. Reuse. | Direct; for developer audiences |
| Proven building blocks for AI agents. | Descriptive subtitle under the name |
| Your agent’s favorite tool, close at hand. | Marketing copy, the pouch idea |
| Crack it with something that works. | Playful; social posts |

## Voice and tone

The voice is warm and playful on the surface, precise underneath. The otter brings the charm; the docs and the product stay exact, because agents and developers act on them.

| Context | Tone | Example |
| --- | --- | --- |
| Homepage, social posts | Playful, short | Keep a good rock. Your agent will thank you. |
| Docs, card schema, CLI help | Plain and precise, no jokes | `otto find` searches your local datasets by intent. |
| Errors and warnings | Calm, direct, actionable | This card is behind the latest release. Run `otto check portiko` to refresh. |
| Security and advisories | Serious, no mascot | Version 1.4.0 is yanked. Upgrade to 1.4.1. |

Write in short sentences with plain words. Use otter puns sparingly, at most one per page, and never in docs, errors or security notices.

## Mascot

The full character sheet, the final palette, fonts and the image prompts are in [design-system.md](design-system.md), which supersedes the palette and prompts below where they differ.

The mascot is Otto, a cute, friendly sea otter, usually floating on its back, holding a smooth gray rock with both paws, with a second rock visible in the pouch under its forearm.

**Character traits**

- Clever and handy, never smug or sly
- Calm and content, floating rather than rushing
- Proud of its rock, the way a maker is proud of a favorite tool

**Signature details** (keep these in every depiction)

- The rock: smooth, rounded, gray, slightly larger than its paws
- The pouch: a visible fold under the left forearm, often with a rock tucked in
- Warm brown fur with a lighter cream face and whiskers

**Poses for the set**

1. Floating on its back, rock on its belly (primary)
2. Tucking a rock into its pouch (sync, saving)
3. Cracking a shell with the rock (success, task done)
4. Holding up a rock to show it (found a match)
5. Handing a rock to another otter (sharing, publishing)
6. Asleep, floating, holding the rock (idle, offline)
7. Looking puzzled at an empty paw (no results, empty state)

## Logo and mark

The logo has two parts: a simplified otter mark and a wordmark. Both are still to be designed; these are the requirements.

**Mark**

- The otter’s head and paws holding the rock, simplified to flat shapes
- Readable at 32 px as a favicon and at 16 px in a browser tab (the rock may be the only detail that survives at 16 px)
- Works in full color, single color and reversed (light on dark)

**Wordmark**

- “Crafty Sea Otter” set in the display typeface
- Stacked version for square spaces, single-line version for headers

**Lockups**

| Lockup | Use |
| --- | --- |
| Mark alone | Favicon, app icon, avatar on GitHub, Bluesky and Mastodon |
| Mark + single-line wordmark | Website header, docs header |
| Mark + stacked wordmark | Stickers, slides, social cards |

Keep clear space around the mark equal to the height of the rock.

## Color palette

The palette comes from the otter and its water: warm fur, a cream face, kelp and deep sea, with a gray rock and a gold accent. Values are a proposed starting point; adjust once the mascot art exists and sample from it.

| Name | Hex | Role | Contrast |
| --- | --- | --- | --- |
| Deep Sea | #12343B | Primary text, dark backgrounds | 13.3:1 on white, 11.4:1 on Cream |
| Kelp Teal | #1F6F6B | Primary brand color, links, buttons | 5.9:1 on white, 5.1:1 on Cream |
| Otter Brown | #6B4A32 | Mascot fur, secondary accents, headings | 7.9:1 on white, 6.8:1 on Cream |
| Cream | #F6EDDD | Page background, mascot face | Use under Deep Sea, Teal or Brown text |
| Rock Gray | #8A8F93 | The rock, borders, muted UI | 3.3:1 on white: large text and graphics only |
| Sunset Gold | #E8A33D | Highlights, badges, call-to-action accents | 6.2:1 on Deep Sea; 2.2:1 on white, never for text on light backgrounds |

Contrast ratios are WCAG 2 figures computed from the hex values. Body text needs 4.5:1, so Rock Gray and Sunset Gold never carry body text on light backgrounds.

## Typography

Use a rounded, friendly display face for the brand and a plain, highly legible face for everything people read closely. All three suggestions are free, open-licensed fonts on Google Fonts.

| Role | Typeface | Use |
| --- | --- | --- |
| Display | Fredoka (SemiBold) | Wordmark, homepage headlines, stickers |
| Body and UI | Inter (Regular, Medium, SemiBold) | Docs, site copy, app UI, card pages |
| Code | JetBrains Mono (Regular) | CLI examples, card JSON, code blocks |

Keep Fredoka to headlines and the wordmark. Docs headings use Inter SemiBold so reference pages stay calm and dense.

## Vocabulary and product naming

The otter vocabulary is used where it helps people remember a concept, and plain technical terms stay alongside it so nobody has to learn a metaphor to use the product.

| Plain term | Otter term | Where the otter term appears |
| --- | --- | --- |
| Package card | Rock | Marketing, homepage, mascot art |
| Local synced datasets | Pouch | Marketing, CLI status line (“3 datasets in your pouch”) |
| Dataset | Dataset | Everywhere; no metaphor |
| Community of maintainers | Raft | Community pages, contributor program |
| CLI | `otto` (alias: `cso`) | Docs and terminal |

In docs, schemas, APIs and error messages, always use the plain term. The card schema field is `card`, never `rock`.

## Image generator prompts

Generate the primary mascot first and settle the character, then pass that image back in as a reference for every other prompt so the otter stays consistent. The hex values match the palette above.

**Primary mascot**

> A cute, friendly sea otter floating on its back in calm water, holding a smooth gray rock on its belly with both paws. The loose skin pouch under its left forearm is visible with a second small rock tucked inside. Flat vector illustration, clean outlines, soft rounded shapes, warm brown fur (#6B4A32) with a cream face (#F6EDDD), kelp teal water (#1F6F6B). Simple and iconic enough to work as an app icon. Plain white background, no text.

**Logo mark**

> Minimal logo of a sea otter’s head and paws holding a small smooth gray rock, geometric flat design, three colors only (warm brown #6B4A32, cream #F6EDDD, deep sea #12343B), thick consistent line weight, readable at 32 pixels as a favicon. Centered on a white background, no text, no gradients.

**Homepage hero**

> Wide illustration of a cheerful sea otter floating in a kelp forest at golden hour, pulling a smooth gray rock from the pouch under its arm, while a small raft of otters floats nearby, each holding its own rock. Warm storybook style blended with clean flat vector shapes, teal water, gold sky (#E8A33D). Empty space on the left third for a headline. No text in the image.

**Sticker sheet**

> Sticker sheet of the same cute sea otter character in seven poses: floating with a rock on its belly, tucking a rock into its arm pouch, cracking a shell with a rock, holding a rock up proudly, handing a rock to another otter, asleep floating with a rock, and looking puzzled at an empty paw. Flat vector style, thick white sticker border around each, consistent character design, white background, no text.

**Social card background**

> Simple horizontal banner, 1200 by 630 pixels, cream background (#F6EDDD) with a sea otter floating in the lower right corner holding a gray rock, gentle teal water line along the bottom, large empty area on the left for text. Flat vector style, no text.

## Domains and handles

Register the primary domain and claim the handles before announcing, so nobody takes them in between.

| Asset | Target | Status (Dec 20, 2026) | Purpose |
| --- | --- | --- | --- |
| Primary domain | craftyseaotter.com | Available on Instant Domain Search | Brand site, docs |
| Short API domain | otterrock.dev | Available on Instant Domain Search | Registry and manifest URLs for agents and the CLI |
| GitHub org | craftyseaotter | Not checked | CLI, schema, client libraries |
| Bluesky | @craftyseaotter.com (domain handle) | Available once the domain is registered | Announcements |
| Mastodon | @craftyseaotter on a chosen instance | Not checked | Announcements |
| Short-form video | craftyseaotter on TikTok, Reels and Shorts | Not checked | Mascot clips, demos |

The long brand domain is for people. Agents and the CLI should use the short API domain, which is easier to type and keeps machine URLs separate from the marketing site. Confirm availability at a registrar before buying; Instant Domain Search answers from its own index.

## Do and don’t

| Do | Don’t |
| --- | --- |
| Show the otter with its rock or pouch in every mascot appearance | Draw the otter without the rock; the rock is the story |
| Keep the otter cute, calm and capable | Make it smug, sneaky or winking; “crafty” means clever, not sly |
| Use the mascot on the homepage, social posts, stickers, empty states | Put the mascot in error messages, security advisories or the card schema |
| Use plain technical terms in docs and APIs | Rename technical concepts after otter things in code or schemas |
| Write “Crafty Sea Otter” in full the first time on a page; `otto` appears only as the command, in code format | Shorten the product name to “CSO” in prose |
| Keep text on light backgrounds in Deep Sea, Kelp Teal or Otter Brown | Set body text in Rock Gray or Sunset Gold on light backgrounds |
| Use one otter pun per page at most | Stack puns (“otterly”, “shell-ebrate”) in product copy |

## Open decisions

- [ ] Register craftyseaotter.com and a short API domain (otterrock.dev or another)
- [ ] Claim the GitHub org, Bluesky, Mastodon and short-form video handles
- [x] Mascot name: Otto (decided Dec 20, 2026)
- [x] CLI name: `otto`, after the mascot, with `cso` as an optional alias (decided Dec 20, 2026; replaces `cso` with alias `otter`)
- [ ] Choose the primary tagline (“Keep a good rock.” is the lead candidate)
- [ ] Generate the primary mascot and lock the character design
- [ ] Commission or generate the logo mark and wordmark from the locked mascot
- [ ] Re-sample the color palette from the final mascot art and recheck contrast
- [ ] Run a fuller trademark check (USPTO and common-law use) before filing anything; a prefix search for “crafty otter” found no US federal marks on Dec 20, 2026
